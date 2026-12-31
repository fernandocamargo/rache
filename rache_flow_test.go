package rache

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/everything-dies/mechanization-takes-command/platform/fake"
	"github.com/everything-dies/mechanization-takes-command/platform/postgres"
	"github.com/everything-dies/mechanization-takes-command/platform/storetest"
	"github.com/fernandocamargo/rache/adapters/esocial"
	"github.com/fernandocamargo/rache/app"
	"github.com/fernandocamargo/rache/service"
	"github.com/riverqueue/river"
)

type flowAttempt struct {
	release chan struct{}
	done    chan error
}
type gatedFlowJobs struct {
	*postgres.Jobs
	attempts chan flowAttempt
}

func (jobs *gatedFlowJobs) RegisterTracked(queue string, workers int, timeout time.Duration, work func(context.Context, platform.JobRef, string, string, int) error, prune func(context.Context) error) error {
	return jobs.Jobs.RegisterTracked(queue, workers, timeout, func(ctx context.Context, job platform.JobRef, tenant, id string, attempt int) error {
		gate := flowAttempt{make(chan struct{}), make(chan error, 1)}
		select {
		case jobs.attempts <- gate:
		case <-ctx.Done():
			return ctx.Err()
		}
		select {
		case <-gate.release:
		case <-ctx.Done():
			return ctx.Err()
		}
		err := work(ctx, job, tenant, id, attempt)
		gate.done <- err
		return err
	}, prune)
}

type gatedFlowSchedule struct {
	platform.ScheduleStore
	release <-chan struct{}
}

func (gate gatedFlowSchedule) Decide(ctx context.Context, key platform.ScheduleKey, at time.Time, minHold, maxHold time.Duration) (platform.TickDecision, error) {
	if key.Name == "dispatch-filing.poll" {
		select {
		case <-gate.release:
		case <-ctx.Done():
			return platform.TickDecision{}, ctx.Err()
		}
	}
	return gate.ScheduleStore.Decide(ctx, key, at, minHold, maxHold)
}
func TestDispatchFilingFlow(t *testing.T) {
	ctx := t.Context()
	pool := storetest.New(t, `INSERT INTO public.tenants (id,name,region) VALUES ('flow','Synthetic','one')`,
		`INSERT INTO public.sst_cases (tenant,id,worker_actor,employer_cnpj,exam_type,status,journey_id,journey_version,created_at) VALUES ('flow','case-a','worker-a','synthetic-employer','synthetic-exam','open','delegated-filing','1.0.0',now()),('flow','case-b','worker-b','synthetic-employer','synthetic-exam','open','delegated-filing','1.0.0',now())`,
		`INSERT INTO public.authority_grants (tenant,id,employer_cnpj,grantee_actor,scope,status,created_at) VALUES ('flow','grant-a','synthetic-employer','rep-a','esocial_filing','active',now()),('flow','grant-b','synthetic-employer','rep-b','esocial_filing','active',now())`,
		`INSERT INTO public.esocial_filings (tenant,id,case_id,grant_id,event_code,status,created_at) VALUES ('flow','filing-a','case-a','grant-a','S-2220','queued',now()),('flow','filing-b','case-b','grant-b','S-2220','queued',now())`)
	admin := storetest.Admin(t, pool)
	var pgVersion int
	if err := admin.QueryRow(ctx, `SELECT current_setting('server_version_num')::int`).Scan(&pgVersion); err != nil || pgVersion/10000 != 17 {
		t.Fatalf("PostgreSQL 17 required: %d %v", pgVersion, err)
	}
	clock := platform.WallClock{}
	grants := map[string][]string{"flow": {"write"}}
	identities := fake.Tokens{"a": {UserID: "rep-a", Tenant: "flow", Grants: grants}, "b": {UserID: "rep-b", Tenant: "flow", Roles: []string{"operator"}, Grants: grants}, "admin": {UserID: "admin", Tenant: "flow", Roles: []string{"authority_admin"}, Grants: grants, AuthMethods: []string{"pwd", "otp"}, AuthTime: clock.Now()}}
	jobs := &gatedFlowJobs{Jobs: postgres.NewWorkerJobs(pool, river.Config{TestOnly: true, LeaderElectionDisabled: true}), attempts: make(chan flowAttempt, 2)}
	allowPoll := make(chan struct{})
	deps := platform.Dependencies{Store: postgres.New(pool, postgres.WithMigrations(os.DirFS("store/migrations"))), Clock: clock, Logger: &fake.Logger{}, Tokens: identities, AccessAuditor: postgres.NewAccessAuditor(pool), Queue: &fake.Queue{Topics: map[string]bool{"sst.filing.lifecycle": true}}, Flows: postgres.Flows{}, Jobs: jobs, Deployment: platform.Deployment{Region: "one", Intervals: map[string]time.Duration{"dispatch-filing.sweep": time.Hour, "dispatch-filing.poll": time.Second}}}
	deps.Tenants = postgres.NewTenants(pool, deps.Deployment)
	deps.Schedules = gatedFlowSchedule{ScheduleStore: postgres.NewScheduleStore(pool), release: allowPoll}
	client := &esocial.SyntheticClient{}
	svc, err := service.NewServiceWithServices(deps, app.Services{Esocial: app.NewEsocial(client)})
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
	request := func(method, path, token, key string, want int) map[string]any {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, server.URL+path, strings.NewReader(`{}`))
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
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != want {
			t.Fatalf("%s %s: %d: %s", method, path, resp.StatusCode, body)
		}
		var output map[string]any
		if len(body) > 0 {
			if err = json.Unmarshal(body, &output); err != nil {
				t.Fatal(err)
			}
		}
		return output
	}
	nextAttempt := func() flowAttempt {
		t.Helper()
		select {
		case a := <-jobs.attempts:
			return a
		case <-time.After(15 * time.Second):
			t.Fatal("dispatch attempt did not start")
			return flowAttempt{}
		}
	}
	finish := func(a flowAttempt) error {
		t.Helper()
		close(a.release)
		select {
		case err := <-a.done:
			return err
		case <-time.After(15 * time.Second):
			t.Fatal("dispatch attempt did not finish")
			return nil
		}
	}
	result := request("POST", "/filings/filing-a/dispatch", "a", "flow-a", http.StatusAccepted)
	a := nextAttempt()
	runA := result["id"].(string)
	request("POST", "/filing-dispatches/"+runA+"/reconcile", "a", "denied", http.StatusForbidden)
	nonReceipt := request("POST", "/filing-dispatches/"+runA+"/reconcile", "b", "reconcile-a", http.StatusOK)
	if nonReceipt["outcome"] != "authoritative-non-receipt" {
		t.Fatalf("non receipt: %v", nonReceipt)
	}
	request("POST", "/authority-grants/grant-a/revoke", "admin", "revoke-a", http.StatusOK)
	if err := finish(a); err == nil {
		t.Fatal("revoked dispatch succeeded")
	}
	if client.TransmitCalls() != 0 {
		t.Fatal("revoked dispatch transmitted")
	}
	var denials int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM public.access_audit WHERE feature='dispatch-filing' AND action='dispatch' AND decision='deny'`).Scan(&denials); err != nil || denials != 1 {
		t.Fatalf("revocation audit: %d %v", denials, err)
	}
	runID, ok := result["id"].(string)
	if !ok || runID == "" {
		t.Fatalf("missing run ID: %v", result)
	}
	request("GET", "/filing-dispatches/"+runID, "a", "", http.StatusForbidden)
	resultB := request("POST", "/filings/filing-b/dispatch", "b", "flow-b", http.StatusAccepted)
	b := nextAttempt()
	if err := finish(b); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if client.TransmitCalls() != 1 {
		t.Fatalf("transmit calls: %d", client.TransmitCalls())
	}
	runB := resultB["id"].(string)
	reconcile := func(key, want string) {
		t.Helper()
		got := request("POST", "/filing-dispatches/"+runB+"/reconcile", "b", key, http.StatusOK)
		if got["outcome"] != want || got["protocol_ref"] != "synthetic-1" {
			t.Fatalf("reconciliation: %v", got)
		}
	}
	reconcile("reconcile-pending", "found-protocol")
	if err := client.SetProtocolStatus("synthetic-1", "rejected"); err != nil {
		t.Fatal(err)
	}
	reconcile("reconcile-rejected", "found-rejection")
	if err := client.SetProtocolStatus("synthetic-1", "accepted"); err != nil {
		t.Fatal(err)
	}
	reconcile("reconcile-accepted", "found-acceptance")
	close(allowPoll)
	deadline, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	ticks := time.NewTicker(20 * time.Millisecond)
	defer ticks.Stop()
	for {
		var status, protocol string
		err := admin.QueryRow(deadline, `SELECT status,protocol_ref FROM public.esocial_filings WHERE tenant='flow' AND id='filing-b'`).Scan(&status, &protocol)
		if err != nil {
			t.Fatalf("waiting for filing acceptance: %v", err)
		}
		if status == "accepted" {
			if protocol != "synthetic-1" {
				t.Fatalf("protocol: %q", protocol)
			}
			var evidenceCount, outboxCount int
			err = admin.QueryRow(deadline, `SELECT (SELECT count(*) FROM public.case_evidence_events WHERE tenant='flow' AND case_id='case-b' AND event_kind='filing_accepted'), (SELECT count(*) FROM public.outbox_messages WHERE tenant='flow' AND topic='sst.filing.lifecycle')`).Scan(&evidenceCount, &outboxCount)
			if err != nil || evidenceCount != 1 || outboxCount != 1 {
				t.Fatalf("atomic completion: evidence %d outbox %d: %v", evidenceCount, outboxCount, err)
			}
			break
		}
		select {
		case <-deadline.Done():
			t.Fatalf("waiting for filing acceptance: %v", deadline.Err())
		case <-ticks.C:
		}
	}
}
