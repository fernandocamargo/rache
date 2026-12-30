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
