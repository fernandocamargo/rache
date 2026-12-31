package rache

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/everything-dies/mechanization-takes-command/platform/repro"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type rehydrateExecutor struct{ conn *pgx.Conn }

func (e rehydrateExecutor) Exec(ctx context.Context, sql string) error {
	_, err := e.conn.Exec(ctx, sql)
	return err
}

func TestRacheBugObfuscationAndPG17Rehydration(t *testing.T) {
	const caseID = "aaaaaaaa-1111-4111-8111-111111111111"
	const note = "Severe lumbar hernia — confidential clinical findings"
	secrets := []string{"123.456.789-00", "dr.silva@clinic.example.br", note, "sensitive-token", "sensitive-cookie", caseID}
	raw := repro.Bundle{
		Version: 1, TraceID: "synthetic-incident", Feature: "escalate-filing", Method: "POST",
		Path:      "/v1/cases/" + caseID + "/escalate",
		Request:   repro.HTTPMessage{Headers: map[string]string{"Authorization": "Bearer " + secrets[3], "Cookie": "session=" + secrets[4]}, Body: json.RawMessage(fmt.Sprintf(`{"case_id":%q}`, caseID))},
		Response:  repro.HTTPResponse{Status: 500, Body: json.RawMessage(`{"error":"filing escalation failed"}`)},
		FlowState: json.RawMessage(fmt.Sprintf(`{"case_id":%q}`, caseID)),
		Tables: map[string][]map[string]any{
			"repro_sst_cases":   {{"id": caseID, "tenant_id": "synthetic-tenant", "worker_cpf": secrets[0], "clinical_notes": note}},
			"repro_sst_filings": {{"id": "bbbbbbbb-2222-4222-8222-222222222222", "case_id": caseID, "physician_email": secrets[1], "status": "failed"}},
		},
	}
	policy := repro.Policy{PseudonymizeClasses: []string{"identifier", "contact"}, RedactClasses: []string{"clinical_detail"}, FieldClasses: map[string]string{
		"id": "identifier", "case_id": "identifier", "tenant_id": "identifier", "worker_cpf": "identifier", "physician_email": "contact", "clinical_notes": "clinical_detail",
	}}
	clean, err := repro.Sanitize(raw, policy)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(clean.Path, "/")
	if len(parts) != 5 || parts[0] != "" || parts[1] != "v1" || parts[2] != "cases" || parts[4] != "escalate" {
		t.Fatalf("unexpected path: %q", clean.Path)
	}
	pseudo := parts[3]
	parsed, err := uuid.Parse(pseudo)
	if err != nil || parsed.String() != pseudo || parsed.Version() != 4 || parsed.Variant() != uuid.RFC4122 || pseudo == caseID {
		t.Fatalf("invalid pseudonym: %q", pseudo)
	}
	var request, flow map[string]string
	if err := json.Unmarshal(clean.Request.Body, &request); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(clean.FlowState, &flow); err != nil {
		t.Fatal(err)
	}
	if clean.Tables["repro_sst_cases"][0]["id"] != pseudo || clean.Tables["repro_sst_filings"][0]["case_id"] != pseudo || request["case_id"] != pseudo || flow["case_id"] != pseudo {
		t.Fatal("case identity diverged")
	}
	assertNoSecrets := func(label string, data []byte) {
		t.Helper()
		for _, secret := range secrets {
			if strings.Contains(string(data), secret) {
				t.Fatalf("%s contains a raw sensitive value", label)
			}
		}
	}
	data, err := json.Marshal(clean)
	if err != nil {
		t.Fatal(err)
	}
	assertNoSecrets("bundle", data)
	path := filepath.Join(t.TempDir(), "bundle.json")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) []byte {
		t.Helper()
		out, err := exec.CommandContext(t.Context(), "go", append([]string{"tool", "mtc"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("mtc %v: %s: %v", args, out, err)
		}
		return out
	}
	sqlArgs := []string{"-repro-sql", "-repro-table-order", "repro_sst_cases,repro_sst_filings", path}
	sql := string(run(sqlArgs...))
	if sql != string(run(sqlArgs...)) {
		t.Fatal("SQL is not deterministic")
	}
	parent, child := strings.Index(sql, `INSERT INTO "repro_sst_cases"`), strings.Index(sql, `INSERT INTO "repro_sst_filings"`)
	if !strings.HasPrefix(sql, "BEGIN;\n") || !strings.HasSuffix(sql, "COMMIT;\n") || parent < 0 || child <= parent || !strings.Contains(sql, pseudo) {
		t.Fatalf("unexpected SQL: %s", sql)
	}
	assertNoSecrets("SQL", []byte(sql))
	ts := run("-repro-ts", path)
	if !strings.Contains(string(ts), "export function createReproFetch(") || !strings.Contains(string(ts), `"path": "`+clean.Path+`"`) {
		t.Fatalf("unexpected TypeScript: %s", ts)
	}
	assertNoSecrets("TypeScript", ts)

	url := os.Getenv("STORETEST_DATABASE_URL")
	if url == "" {
		t.Log("STORETEST_DATABASE_URL not set; live rehydration skipped")
		return
	}
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	var version int
	if err = conn.QueryRow(ctx, "SELECT current_setting('server_version_num')::integer").Scan(&version); err != nil || version < 170000 || version >= 180000 {
		t.Fatalf("PostgreSQL 17 required: %d %v", version, err)
	}
	_, err = conn.Exec(ctx, `CREATE TEMP TABLE repro_sst_cases (id uuid PRIMARY KEY, tenant_id text NOT NULL, worker_cpf text NOT NULL, clinical_notes text NOT NULL);
CREATE TEMP TABLE repro_sst_filings (id uuid PRIMARY KEY, case_id uuid NOT NULL REFERENCES repro_sst_cases(id), physician_email text NOT NULL, status text NOT NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	if err = repro.Rehydrate(ctx, rehydrateExecutor{conn}, clean, repro.SQLOptions{TableOrder: []string{"repro_sst_cases", "repro_sst_filings"}}); err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec(ctx, sql); err != nil {
		t.Fatalf("generated SQL: %v", err)
	}
	var gotNote, gotEmail string
	if err = conn.QueryRow(ctx, `SELECT c.clinical_notes, f.physician_email FROM repro_sst_cases c JOIN repro_sst_filings f ON f.case_id = c.id WHERE c.id = $1::uuid`, pseudo).Scan(&gotNote, &gotEmail); err != nil {
		t.Fatal(err)
	}
	if gotNote != fmt.Sprintf("<redacted:len=%d>", len(note)) || gotEmail != clean.Tables["repro_sst_filings"][0]["physician_email"] || !strings.HasPrefix(gotEmail, "pseudo_") || !strings.HasSuffix(gotEmail, "@example.invalid") {
		t.Fatalf("unexpected rehydrated values: %q %q", gotNote, gotEmail)
	}
}
