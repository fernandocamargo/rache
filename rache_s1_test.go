package rache

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/everything-dies/mechanization-takes-command/platform/fake"
	"github.com/everything-dies/mechanization-takes-command/platform/postgres"
	"github.com/everything-dies/mechanization-takes-command/platform/storetest"
	"github.com/fernandocamargo/rache/service"
	"github.com/riverqueue/river"
	"os"
	"os/exec"
	"reflect"
	"testing"
	"time"

	showaso "github.com/fernandocamargo/rache/features/show-aso"
	clinical "github.com/fernandocamargo/rache/features/show-clinical-record"
)

func TestStaticClassificationAndJourneyAudit(t *testing.T) {
	data, err := os.ReadFile("store/classes.json")
	if err != nil {
		t.Fatal(err)
	}
	var policy struct {
		Restricted []string `json:"restricted"`
	}
	if err := json.Unmarshal(data, &policy); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(policy.Restricted, []string{"clinical_detail", "credential_secret"}) {
		t.Fatalf("unexpected restricted classes: %v", policy.Restricted)
	}
	fitness, ok := reflect.TypeOf(showaso.Output{}).FieldByName("FitForDuty")
	if !ok || fitness.Tag.Get("mtc") != "class=health_conclusion" {
		t.Fatal("fitness conclusion classification is missing")
	}
	if _, ok := reflect.TypeOf(showaso.Output{}).FieldByName("ClinicalNotes"); ok {
		t.Fatal("clinical notes must not be in the certificate output")
	}
	notes, ok := reflect.TypeOf(clinical.Output{}).FieldByName("ClinicalNotes")
	if !ok || notes.Tag.Get("mtc") != "class=clinical_detail" {
		t.Fatal("clinical notes classification is missing")
	}
	for _, args := range [][]string{{"tool", "mtc", "-journey-audit", "-fail-on", "ERROR"}, {"tool", "mtc", "-lint-migrations", "-fail-on", "ERROR"}} {
		cmd := exec.Command("go", args...)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %v: %v\n%s", args, err, output)
		}
	}
}

func TestMain(m *testing.M) { storetest.Run(m, os.DirFS("store/migrations")) }

func TestScenarioS1AuthorityRevocationAndClassification(t *testing.T) {
	ctx := t.Context()
	pool := storetest.New(t, `INSERT INTO public.tenants (id, name, region) VALUES ('s1', 'Synthetic', 'one'), ('s1-other', 'Synthetic other', 'one')`)
	admin := storetest.Admin(t, pool)
	var version int
	if err := admin.QueryRow(ctx, `SELECT current_setting('server_version_num')::int`).Scan(&version); err != nil || version/10000 != 17 {
		t.Fatalf("PostgreSQL 17 required: version %d, error %v", version, err)
	}
	var forced int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM pg_class WHERE oid IN ('public.sst_cases'::regclass, 'public.authority_grants'::regclass, 'public.esocial_filings'::regclass, 'public.aso_certificates'::regclass) AND relrowsecurity AND relforcerowsecurity`).Scan(&forced); err != nil || forced != 4 {
		t.Fatalf("FORCE RLS: %d tables, error %v", forced, err)
	}
	clock := fake.NewControlledClock()
	grants := map[string][]string{"s1": {"write"}}
	identities := fake.Tokens{
		"other-token":     {UserID: "doctor-other", Tenant: "s1-other", Roles: []string{"physician"}, Grants: map[string][]string{"s1-other": {"write"}}},
		"physician-token": {UserID: "dr-silva", Tenant: "s1", Roles: []string{"physician", "operator"}, Grants: grants},
		"agent-token":     {UserID: "agent-user", AgentID: "bot-01", OwnerID: "owner-01", Tenant: "s1", Roles: []string{"physician", "operator"}, Grants: grants},
		"rep-token":       {UserID: "rep-almeida", Tenant: "s1", Roles: []string{"representative", "operator"}, Grants: grants},
		"worker-token":    {UserID: "worker-costa", Tenant: "s1", Roles: []string{"worker"}, Grants: grants},
		"admin-token":     {UserID: "admin-synthetic", Tenant: "s1", Roles: []string{"authority_admin"}, Grants: grants, AuthMethods: []string{"pwd", "otp"}, AuthTime: clock.Now()},
		"admin-no-mfa":    {UserID: "admin-synthetic", Tenant: "s1", Roles: []string{"authority_admin"}, Grants: grants, AuthMethods: []string{"pwd"}, AuthTime: clock.Now()},
	}
	agents := postgres.NewAgents(pool)
	if err := agents.Upsert(ctx, platform.AgentCredentials{ID: "bot-01", OwnerID: "owner-01", Tenant: "s1", Roles: []string{"physician", "operator"}, Grants: grants, Active: true}); err != nil {
		t.Fatal(err)
	}
	deps := platform.Dependencies{Store: postgres.New(pool, postgres.WithMigrations(os.DirFS("store/migrations"))), Clock: clock, Logger: &fake.Logger{}, Tokens: identities, Agents: agents, AccessAuditor: postgres.NewAccessAuditor(pool), Queue: &fake.Queue{Topics: map[string]bool{"sst.filing.lifecycle": true}}, Flows: postgres.Flows{}, Jobs: postgres.NewWorkerJobs(pool, river.Config{TestOnly: true, LeaderElectionDisabled: true}), Schedules: postgres.NewScheduleStore(pool), Deployment: platform.Deployment{Region: "one", Intervals: map[string]time.Duration{"dispatch-filing.sweep": time.Hour, "dispatch-filing.poll": time.Hour}}}
	deps.Tenants = postgres.NewTenants(pool, deps.Deployment)
	svc, err := service.NewService(deps)
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := svc.Stop(context.WithoutCancel(ctx)); err != nil {
			t.Error(err)
		}
	})
	server := httptest.NewServer(svc.HTTP)
	defer server.Close()
	request := func(method, path, token, body, key string, want int) map[string]any {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, resp.StatusCode, want, data)
		}
		var result map[string]any
		if len(data) > 0 {
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatalf("%s %s: %v: %s", method, path, err, data)
			}
		}
		return result
	}
	requireID := func(result map[string]any) string {
		t.Helper()
		id, ok := result["id"].(string)
		if !ok || id == "" {
			t.Fatalf("missing ID: %v", result)
		}
		return id
	}
	caseID := requireID(request("POST", "/cases", "physician-token", `{"worker_actor":"worker-costa","employer_cnpj":"synthetic-employer","exam_type":"synthetic-exam"}`, "", 201))
	grantID := requireID(request("POST", "/authority-grants", "admin-token", `{"employer_cnpj":"synthetic-employer","grantee_actor":"rep-almeida","scope":"esocial_filing"}`, "", 201))
	aso := "/cases/" + caseID + "/aso"
	clinical := "/cases/" + caseID + "/clinical"
	filing := "/cases/" + caseID + "/filings"
	sign := `{"fit_for_duty":true,"clinical_notes":"synthetic clinical detail","signed_by_crm":"synthetic-crm"}`
	request("POST", aso, "agent-token", sign, "", 403)
	checkAudit := func(feature, agent string, want int) {
		t.Helper()
		var count int
		err := admin.QueryRow(ctx, `SELECT count(*) FROM public.access_audit WHERE feature=$1 AND decision='deny' AND ($2 = '' OR agent_id=$2)`, feature, agent).Scan(&count)
		if err != nil || count < want {
			t.Fatalf("audit %s: count %d, error %v", feature, count, err)
		}
	}
	checkAudit("sign-aso", "bot-01", 1)
	request("POST", aso, "physician-token", sign, "", 201)
	result := request("GET", aso, "worker-token", "", "", 200)
	if result["fit_for_duty"] != true {
		t.Fatalf("fitness: %v", result)
	}
	if _, ok := result["clinical_notes"]; ok {
		t.Fatalf("clinical detail leaked: %v", result)
	}
	result = request("GET", clinical, "physician-token", "", "", 200)
	if result["clinical_notes"] != "synthetic clinical detail" {
		t.Fatalf("clinical detail: %v", result)
	}
	request("GET", clinical, "worker-token", "", "", 403)
	payload := `{"event_code":"S-2220"}`
	result = request("POST", filing, "rep-token", payload, "filing-s1-key", 201)
	filingID := requireID(result)
	escalation := "/filings/" + filingID + "/escalations"
	request("POST", escalation, "rep-token", `{}`, "escalate-denied", 403)
	request("POST", escalation, "other-token", `{}`, "escalate-other", 404)
	receipt := request("POST", escalation, "physician-token", `{}`, "escalate-s1", 201)
	if requireID(receipt) == "" || receipt["filing_id"] != filingID || receipt["case_id"] != caseID || receipt["status"] != "review-requested" {
		t.Fatalf("escalation receipt: %v", receipt)
	}
	replay := request("POST", escalation, "physician-token", `{}`, "escalate-s1", 201)
	if replay["id"] != receipt["id"] {
		t.Fatalf("escalation replay: %v", replay)
	}
	if result["status"] != "queued" || result["grant_id"] != grantID || result["case_id"] != caseID || result["event_code"] != "S-2220" {
		t.Fatalf("filing: %v", result)
	}
	result = request("POST", "/authority-grants/"+grantID+"/revoke", "admin-no-mfa", `{}`, "revoke-s1-key", 403)
	if result["code"] != "step_up_required" {
		t.Fatalf("expected step-up requirement: %v", result)
	}
	request("POST", "/authority-grants/"+grantID+"/revoke", "admin-token", `{}`, "revoke-s1-key", 200)
	var grantStatus, filingStatus string
	err = admin.QueryRow(ctx, `SELECT g.status, f.status FROM public.authority_grants g JOIN public.esocial_filings f ON f.tenant=g.tenant AND f.grant_id=g.id WHERE g.tenant='s1' AND g.id=$1 AND f.id=$2`, grantID, filingID).Scan(&grantStatus, &filingStatus)
	if err != nil || grantStatus != "revoked" || filingStatus != "held_revoked" {
		t.Fatalf("revocation state: grant %s, filing %s, error %v", grantStatus, filingStatus, err)
	}
	request("POST", filing, "rep-token", payload, "filing-s1-fresh", 403)
	checkAudit("submit-filing", "", 1)
	request("POST", filing, "rep-token", payload, "filing-s1-key", 403)
	checkAudit("submit-filing", "", 2)
	request("GET", aso, "worker-token", "", "", 200)
}
