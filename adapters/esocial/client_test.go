package esocial

import (
	"context"
	"testing"
)

func TestSyntheticClient(t *testing.T) {
	var client SyntheticClient
	ctx := context.Background()
	req := TransmitRequest{Key: "synthetic-key", FilingID: "filing-1", EventCode: "S-2220"}
	first, err := client.TransmitBatch(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	again, err := client.TransmitBatch(ctx, req)
	if err != nil || again != first || client.TransmitCalls() != 2 {
		t.Fatalf("repeat: %+v, calls %d, error %v", again, client.TransmitCalls(), err)
	}
	for _, status := range []string{"pending", "accepted", "rejected"} {
		if err := client.SetProtocolStatus(first.ProtocolRef, status); err != nil {
			t.Fatal(err)
		}
		result, err := client.QueryProtocol(ctx, first.ProtocolRef)
		if err != nil || result.Status != status {
			t.Fatalf("status: %+v, error %v", result, err)
		}
	}
	if err := client.SetProtocolStatus("missing", "accepted"); err == nil {
		t.Fatal("unknown protocol accepted")
	}
}

func TestReconcileAttempt(t *testing.T) {
	ctx := context.Background()
	var client SyntheticClient
	req := ReconcileRequest{Key: "attempt", FilingID: "filing"}
	check := func(want string) ReconcileResponse {
		t.Helper()
		got, err := client.ReconcileAttempt(ctx, req)
		if err != nil || got.Outcome != want {
			t.Fatalf("got %+v, %v; want %s", got, err, want)
		}
		return got
	}
	check("authoritative-non-receipt")
	sent, err := client.TransmitBatch(ctx, TransmitRequest{Key: req.Key, FilingID: req.FilingID, EventCode: "S-2220"})
	if err != nil {
		t.Fatal(err)
	}
	if got := check("found-protocol"); got.ProtocolRef != sent.ProtocolRef {
		t.Fatal(got)
	}
	for _, tc := range []struct{ status, outcome string }{{"accepted", "found-acceptance"}, {"rejected", "found-rejection"}} {
		if err := client.SetProtocolStatus(sent.ProtocolRef, tc.status); err != nil {
			t.Fatal(err)
		}
		got := check(tc.outcome)
		if got.ProtocolRef != sent.ProtocolRef || (tc.status == "accepted" && got.ReceiptRef == "") || (tc.status == "rejected" && got.RejectionRef == "") {
			t.Fatal(got)
		}
	}
	if _, err := client.ReconcileAttempt(ctx, ReconcileRequest{Key: req.Key, FilingID: "another"}); err == nil {
		t.Fatal("key associated with another filing accepted")
	}
	if _, err := client.ReconcileAttempt(ctx, ReconcileRequest{}); err == nil {
		t.Fatal("empty request accepted")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := client.ReconcileAttempt(canceled, req); err == nil {
		t.Fatal("canceled request accepted")
	}
}
