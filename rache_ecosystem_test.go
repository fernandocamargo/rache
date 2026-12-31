package rache

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/everything-dies/mechanization-takes-command/platform/fake"
	"github.com/everything-dies/mechanization-takes-command/platform/postgres"
	"github.com/everything-dies/mechanization-takes-command/platform/repro"
	"github.com/everything-dies/mechanization-takes-command/platform/storetest"
	approvals "github.com/everything-dies/mtc-approvals"
	auth "github.com/everything-dies/mtc-auth"
	"github.com/everything-dies/mtc-auth/devidp"
	"github.com/fernandocamargo/rache/service"
	"github.com/riverqueue/river"
)

type provisionedSessions struct{ *auth.MemoryStore }

func (s provisionedSessions) Create(ctx context.Context, session auth.Session) error {
	session.Roles = []string{"authority_admin"}
	session.Grants = map[string][]string{"dev": {"write"}}
	return s.MemoryStore.Create(ctx, session)
}
func (s provisionedSessions) Rotate(ctx context.Context, family, old string, session auth.Session, grace time.Duration) (auth.Session, error) {
	if session.ID != "" {
		session.Roles = []string{"authority_admin"}
		session.Grants = map[string][]string{"dev": {"write"}}
	}
	return s.MemoryStore.Rotate(ctx, family, old, session, grace)
}

func TestRacheBFFStepUpMFA(t *testing.T) {
	ctx := t.Context()
	pool := storetest.New(t, `INSERT INTO public.tenants (id,name,region) VALUES ('dev','Synthetic','one')`, `INSERT INTO public.authority_grants (tenant,id,employer_cnpj,grantee_actor,scope,status,created_at) VALUES ('dev','grant','synthetic','rep','esocial_filing','active',now())`)
	frontend := httptest.NewUnstartedServer(nil)
	url := "http://" + frontend.Listener.Addr().String()
	idp := httptest.NewServer(devidp.New(devidp.Config{ClientID: "client", ClientSecret: "secret", RedirectURL: url + "/auth/callback"}))
	defer idp.Close()
	oidc, err := auth.NewOIDCClient(ctx, auth.OIDCConfig{Issuer: idp.URL, ClientID: "client", ClientSecret: "secret", RedirectURL: url + "/auth/callback", StepUpACRValues: "mfa"})
	if err != nil {
		t.Fatal(err)
	}
	signer, err := auth.NewSigner(nil, "internal", "service", "key")
	if err != nil {
		t.Fatal(err)
	}
	bff, err := auth.NewBFF(auth.BFFConfig{Store: provisionedSessions{auth.NewMemoryStore()}, Signer: signer, OIDC: oidc, StateSecret: []byte("12345678901234567890123456789012"), CookieName: "sid"})
	if err != nil {
		t.Fatal(err)
	}
	deps := platform.Dependencies{Store: postgres.New(pool, postgres.WithMigrations(os.DirFS("store/migrations"))), Clock: platform.WallClock{}, Logger: &fake.Logger{}, Tokens: signer.TokenVerifier(), AccessAuditor: postgres.NewAccessAuditor(pool), Queue: &fake.Queue{Topics: map[string]bool{"sst.filing.lifecycle": true}}, Flows: postgres.Flows{}, Jobs: postgres.NewWorkerJobs(pool, river.Config{TestOnly: true, LeaderElectionDisabled: true}), Schedules: postgres.NewScheduleStore(pool), Deployment: platform.Deployment{Region: "one", Intervals: map[string]time.Duration{"dispatch-filing.sweep": time.Hour, "dispatch-filing.poll": time.Hour}}}
	deps.Tenants = postgres.NewTenants(pool, deps.Deployment)
	svc, err := service.NewService(deps)
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer svc.Stop(context.WithoutCancel(ctx))
	frontend.Config.Handler = bff.Handler(svc.HTTP)
	frontend.Start()
	defer frontend.Close()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	var httpOnly bool
	client := &http.Client{Jar: jar, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.Response != nil {
			for _, c := range req.Response.Cookies() {
				if c.Name == "sid" && c.HttpOnly {
					httpOnly = true
				}
			}
		}
		return nil
	}}
	get := func(path string) string {
		t.Helper()
		res, e := client.Get(url + path)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		b, e := io.ReadAll(res.Body)
		if e != nil || res.StatusCode != 200 {
			t.Fatalf("%s: %d %s %v", path, res.StatusCode, b, e)
		}
		return string(b)
	}
	get("/auth/login?return_to=/auth/session")
	if !httpOnly {
		t.Fatal("missing HttpOnly session cookie")
	}
	session := get("/auth/session")
	if strings.Contains(strings.ToLower(session), "token") || !strings.Contains(session, `"authenticated":true`) {
		t.Fatalf("session: %s", session)
	}
	revoke := func(want int) map[string]any {
		t.Helper()
		req, e := http.NewRequestWithContext(ctx, "POST", url+"/authority-grants/grant/revoke", strings.NewReader(`{}`))
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.Header.Set("Idempotency-Key", "bff-revoke")
		res, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		var body map[string]any
		if e = json.NewDecoder(res.Body).Decode(&body); e != nil {
			t.Fatal(e)
		}
		if res.StatusCode != want {
			t.Fatalf("revoke: %d %v", res.StatusCode, body)
		}
		return body
	}
	if got := revoke(403); got["code"] != "step_up_required" {
		t.Fatalf("challenge: %v", got)
	}
	get("/auth/step-up?return_to=/auth/session")
	if got := revoke(200); got["status"] != "revoked" {
		t.Fatalf("result: %v", got)
	}
}

func TestRacheMultiStageApprovals(t *testing.T) {
	ctx := t.Context()
	pool := storetest.New(t, `INSERT INTO public.tenants (id,name,region) VALUES ('approvals','Synthetic','one'),('other','Synthetic','one')`)
	db := postgres.New(pool, postgres.WithMigrations(os.DirFS("store/migrations")))
	docs := approvals.DocumentStore{}
	tx := func(tenant string, fn func(platform.Tx) error) error {
		return db.Transaction(ctx, platform.TxOptions{Tenant: tenant}, fn)
	}
	policy := approvals.Policy{ID: "high-risk", Name: "High risk filing", Version: 1, Priority: 1, Enabled: true, When: []approvals.Condition{{Field: "risk", Op: "==", Value: "high"}}, Chain: approvals.ChainSpec{DistinctFromInitiator: true, Stages: []approvals.StageSpec{{Name: "safety", Required: 1, AllowedRoles: []string{"safety_engineer"}}, {Name: "accounting", Required: 1, AllowedRoles: []string{"accountant"}}}}}
	hash, err := approvals.CanonicalPayloadHash(map[string]any{"risk": "high"})
	if err != nil {
		t.Fatal(err)
	}
	initiator := platform.Identity{UserID: "alice", Tenant: "approvals", Roles: []string{"safety_engineer"}}
	if err = tx("approvals", func(p platform.Tx) error {
		if e := docs.SavePolicy(p, policy); e != nil {
			return e
		}
		policies, e := docs.ListPolicies(p)
		if e != nil {
			return e
		}
		match, ok, e := approvals.Resolve(policies, map[string]any{"risk": "high"})
		if e != nil {
			return e
		}
		if !ok {
			return errors.New("policy not selected")
		}
		chain, e := approvals.Open("filing", match, hash, initiator)
		if e != nil {
			return e
		}
		return docs.OpenChain(p, chain)
	}); err != nil {
		t.Fatal(err)
	}
	if err = tx("other", func(p platform.Tx) error {
		policies, e := docs.ListPolicies(p)
		if e == nil && len(policies) != 0 {
			return errors.New("tenant policy leaked")
		}
		return e
	}); err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("rollback")
	if err = tx("approvals", func(p platform.Tx) error {
		_, _, e := docs.RecordVote(p, "filing", initiator, hash, "approve", "", time.Now())
		if !errors.Is(e, approvals.ErrSelfApproval) {
			return errors.New("self approval accepted")
		}
		_, _, e = docs.RecordVote(p, "filing", platform.Identity{UserID: "bob", Tenant: "approvals", Roles: []string{"safety_engineer"}}, hash, "approve", "", time.Now())
		if e != nil {
			return e
		}
		return rollback
	}); !errors.Is(err, rollback) {
		t.Fatalf("rollback: %v", err)
	}
	if err = tx("approvals", func(p platform.Tx) error {
		chain, e := docs.GetChain(p, "filing")
		if e != nil {
			return e
		}
		if len(chain.Votes) != 0 {
			return errors.New("vote survived rollback")
		}
		_, done, e := docs.RecordVote(p, "filing", platform.Identity{UserID: "bob", Tenant: "approvals", Roles: []string{"safety_engineer"}}, hash, "approve", "", time.Now())
		if e != nil {
			return e
		}
		if done {
			return errors.New("premature completion")
		}
		chain, done, e = docs.RecordVote(p, "filing", platform.Identity{UserID: "carol", Tenant: "approvals", Roles: []string{"accountant"}}, hash, "approve", "", time.Now())
		if e != nil {
			return e
		}
		if !done || chain.Status != "approved" {
			return errors.New("not approved")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err = tx("approvals", func(p platform.Tx) error {
		chain, e := docs.GetChain(p, "filing")
		if e == nil && (chain.Status != "approved" || len(chain.Votes) != 2) {
			return errors.New("votes not persisted")
		}
		return e
	}); err != nil {
		t.Fatal(err)
	}
}

func TestRacheSanitizedReproBundleAndTSFixture(t *testing.T) {
	ctx := t.Context()
	pool := storetest.New(t, `INSERT INTO public.tenants (id,name,region) VALUES ('repro','Synthetic','one')`, `INSERT INTO public.sst_cases (tenant,id,worker_actor,employer_cnpj,exam_type,status,journey_id,journey_version,created_at) VALUES ('repro','case','12345678900','synthetic','exam','open','delegated-filing','1.0.0',now())`, `INSERT INTO public.aso_certificates (tenant,id,case_id,worker_actor,fit_for_duty,clinical_notes,signed_by_crm,signed_at) VALUES ('repro','cert','case','12345678900',true,'synthetic clinical detail','doctor@example.test',now())`)
	deps := platform.Dependencies{Store: postgres.New(pool, postgres.WithMigrations(os.DirFS("store/migrations"))), Clock: platform.WallClock{}, Logger: &fake.Logger{}, Tokens: fake.Tokens{"physician": {UserID: "doctor", Tenant: "repro", Roles: []string{"physician"}, Grants: map[string][]string{"repro": {"read"}}}}, AccessAuditor: postgres.NewAccessAuditor(pool), Queue: &fake.Queue{Topics: map[string]bool{"sst.filing.lifecycle": true}}, Flows: postgres.Flows{}, Jobs: postgres.NewWorkerJobs(pool, river.Config{TestOnly: true, LeaderElectionDisabled: true}), Schedules: postgres.NewScheduleStore(pool), Deployment: platform.Deployment{Region: "one", Intervals: map[string]time.Duration{"dispatch-filing.sweep": time.Hour, "dispatch-filing.poll": time.Hour}}}
	deps.Tenants = postgres.NewTenants(pool, deps.Deployment)
	svc, err := service.NewService(deps)
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer svc.Stop(context.WithoutCancel(ctx))
	req := httptest.NewRequest("GET", "/cases/case/clinical", nil)
	req.Header.Set("Authorization", "Bearer physician")
	rec := httptest.NewRecorder()
	svc.HTTP.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("clinical: %d %s", rec.Code, rec.Body.String())
	}
	var caseID, cpf, certCase, certCPF, email, notes string
	admin := storetest.Admin(t, pool)
	if err = admin.QueryRow(ctx, `SELECT c.id,c.worker_actor,a.case_id,a.worker_actor,a.signed_by_crm,a.clinical_notes FROM public.sst_cases c JOIN public.aso_certificates a ON a.tenant=c.tenant AND a.case_id=c.id WHERE c.tenant='repro'`).Scan(&caseID, &cpf, &certCase, &certCPF, &email, &notes); err != nil {
		t.Fatal(err)
	}
	var taxonomy struct {
		Classes    []string `json:"classes"`
		Restricted []string `json:"restricted"`
	}
	raw, err := os.ReadFile("store/classes.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &taxonomy); err != nil {
		t.Fatal(err)
	}
	hasPII := false
	for _, c := range taxonomy.Classes {
		if c == "pii" {
			hasPII = true
		}
	}
	if !hasPII {
		t.Fatal("pii class missing")
	}
	bundle := repro.Bundle{Version: 1, TraceID: "trace-repro", Feature: "show-clinical-record", Method: req.Method, Path: req.URL.Path, Request: repro.HTTPMessage{Headers: map[string]string{"Authorization": req.Header.Get("Authorization")}}, Response: repro.HTTPResponse{Status: rec.Code, Body: rec.Body.Bytes()}, Tables: map[string][]map[string]any{"cases": {{"id": caseID, "cpf": cpf}}, "certificates": {{"case_id": certCase, "cpf": certCPF, "email": email, "clinical_notes": notes}}}}
	policy := repro.Policy{RedactClasses: taxonomy.Restricted, PseudonymizeClasses: []string{"pii"}, FieldClasses: map[string]string{"clinical_notes": "clinical_detail", "cpf": "pii", "email": "pii", "id": "pii", "case_id": "pii"}}
	clean, err := repro.Sanitize(bundle, policy)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(clean)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(notes)) || bytes.Contains(data, []byte(cpf)) || bytes.Contains(data, []byte(email)) || bytes.Contains(data, []byte("physician")) {
		t.Fatalf("sensitive data in bundle: %s", data)
	}
	cases, certs := clean.Tables["cases"][0], clean.Tables["certificates"][0]
	if certs["clinical_notes"] != fmt.Sprintf("<redacted:len=%d>", len(notes)) || cases["id"] != certs["case_id"] || cases["cpf"] != certs["cpf"] || !strings.HasSuffix(certs["email"].(string), "@example.invalid") {
		t.Fatalf("sanitization: %v %v", cases, certs)
	}
	second, err := repro.Sanitize(bundle, policy)
	if err != nil {
		t.Fatal(err)
	}
	if second.Tables["cases"][0]["cpf"] == cases["cpf"] {
		t.Fatal("salt reused")
	}
	handler, err := repro.NewMockHandler(clean)
	if err != nil {
		t.Fatal(err)
	}
	if clean.Path == req.URL.Path || !strings.Contains(clean.Path, cases["id"].(string)) {
		t.Fatalf("expected sanitized path to use pseudonymized case id, got %q (raw %q)", clean.Path, req.URL.Path)
	}
	replay := httptest.NewRecorder()
	handler.ServeHTTP(replay, httptest.NewRequest("GET", clean.Path, nil))
	if replay.Code != 200 || replay.Header().Get("X-Trace-Id") != "trace-repro" || !bytes.Equal(replay.Body.Bytes(), clean.Response.Body) {
		t.Fatalf("replay: %d %s", replay.Code, replay.Body.String())
	}
	var ts bytes.Buffer
	if err = repro.WriteTSFixture(&ts, clean); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ts.String(), "export function createReproFetch(") || strings.Contains(ts.String(), notes) {
		t.Fatal("invalid fixture")
	}
}
