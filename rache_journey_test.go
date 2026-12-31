package rache

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRacheJourney(t *testing.T) {
	run := func(args ...string) []byte {
		t.Helper()
		out, err := exec.Command("go", append([]string{"tool", "mtc"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("mtc %v: %v\n%s", args, err, out)
		}
		return out
	}
	audit := run("-journey-audit", "-fail-on", "ERROR")
	if strings.Contains(string(audit), "ERROR") {
		t.Fatalf("audit: %s", audit)
	}
	var anatomy struct {
		Journeys []struct{ ID, Version string } `json:"journeys"`
		Features []struct {
			Name     string
			Journeys []string
		} `json:"features"`
	}
	if err := json.Unmarshal(run("-anatomy-json"), &anatomy); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, j := range anatomy.Journeys {
		if j.ID == "delegated-filing" && j.Version == "1.0.0" {
			found = true
		}
	}
	if !found {
		t.Fatal("journey missing from anatomy")
	}
	for _, name := range []string{"revoke-authority", "dispatch-filing"} {
		found = false
		for _, f := range anatomy.Features {
			if f.Name == name && slices.Contains(f.Journeys, "delegated-filing@1.0.0") {
				found = true
			}
		}
		if !found {
			t.Fatalf("journey missing from feature %s", name)
		}
	}
	cmd := exec.Command("go", "tool", "mtc", "-mcp")
	cmd.Stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"mtc_blast_radius","arguments":{"target":"revoke-authority"}}}` + "\n")
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Error  json.RawMessage `json:"error"`
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(output, &response); err != nil || len(response.Error) != 0 || response.Result.IsError || len(response.Result.Content) != 1 {
		t.Fatalf("MCP response: %s (%v)", output, err)
	}
	var blast struct {
		Journeys []struct {
			ID, Version, SourcePath string
			Bindings, Steps         []string
		}
	}
	if err := json.Unmarshal([]byte(response.Result.Content[0].Text), &blast); err != nil {
		t.Fatal(err)
	}
	found = false
	for _, j := range blast.Journeys {
		if j.ID == "delegated-filing" && j.Version == "1.0.0" && j.SourcePath == "journeys/delegated-filing/1.0.0/journey.json" && slices.Contains(j.Bindings, "revoke-authority") && slices.Contains(j.Steps, "queued") {
			found = true
		}
	}
	if !found {
		t.Fatalf("journey missing from blast radius: %+v", blast.Journeys)
	}

	snapshot := run("-journeys-json")
	var data map[string]any
	if err := json.Unmarshal(snapshot, &data); err != nil {
		t.Fatal(err)
	}
	journeys := data["journeys"].([]any)
	for _, item := range journeys {
		j := item.(map[string]any)
		if j["id"] == "delegated-filing" && j["version"] == "1.0.0" {
			delete(j["bindings"].(map[string]any), "accountant-handoff")
		}
	}
	mutated, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	base, head := filepath.Join(dir, "base.json"), filepath.Join(dir, "head.json")
	if err := os.WriteFile(base, snapshot, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(head, mutated, 0600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("go", "tool", "mtc", "-journey-diff", "-diff-format", "json", "-fail-on", "ERROR", base, head).CombinedOutput()
	if err == nil {
		t.Fatalf("diff unexpectedly succeeded: %s", out)
	}
	var diff struct {
		Diagnostics []struct{ Code, Severity string }
	}
	if err := json.Unmarshal(out, &diff); err != nil {
		t.Fatalf("diff: %s: %v", out, err)
	}
	found = false
	for _, d := range diff.Diagnostics {
		if d.Code == "J006" && d.Severity == "ERROR" {
			found = true
		}
	}
	if !found {
		t.Fatalf("J006 missing: %s", out)
	}
}
