package rache

import (
	"encoding/json"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestCorrectionJourney(t *testing.T) {
	run := func(args ...string) []byte {
		t.Helper()
		out, err := exec.Command("go", append([]string{"tool", "mtc"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("mtc %v: %v\n%s", args, err, out)
		}
		return out
	}
	audit := string(run("-journey-audit", "-fail-on", "ERROR"))
	if !strings.Contains(audit, "INFO J003 delegated-filing@2.0.0: escapable correction loop — requires behavioral termination test: authority-hold, awaiting-result, ready, uncertain") {
		t.Fatal(audit)
	}
	var anatomy struct {
		Journeys []struct{ ID, Version string }
		Features []struct {
			Name     string
			Journeys []string
		}
	}
	if err := json.Unmarshal(run("-anatomy-json"), &anatomy); err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"1.0.0", "2.0.0"} {
		found := false
		for _, j := range anatomy.Journeys {
			if j.ID == "delegated-filing" && j.Version == version {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing journey %s", version)
		}
	}
	for _, name := range []string{"reconcile-intent", "escalate-filing"} {
		found := false
		for _, f := range anatomy.Features {
			if f.Name == name && slices.Contains(f.Journeys, "delegated-filing@2.0.0") {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing journey tag on %s", name)
		}
	}
	cmd := exec.Command("go", "tool", "mtc", "-mcp")
	cmd.Stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"mtc_blast_radius","arguments":{"target":"reconcile-intent"}}}` + "\n")
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Error  json.RawMessage
		Result struct {
			IsError bool `json:"isError"`
			Content []struct{ Text string }
		}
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
	found := false
	for _, j := range blast.Journeys {
		if j.ID == "delegated-filing" && j.Version == "2.0.0" && j.SourcePath == "journeys/delegated-filing/2.0.0/journey.json" && reflect.DeepEqual(j.Bindings, []string{"reconcile-intent"}) && reflect.DeepEqual(j.Steps, []string{"uncertain"}) {
			found = true
		}
	}
	if !found {
		t.Fatalf("unexpected journeys: %+v", blast.Journeys)
	}
}
