package custody

import (
	"testing"
	"time"
)

func TestChain(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	payload := []byte("artifact")
	a := NewArtifact("tenant", "text/plain", "doctor", "restricted", at, payload)
	var c CustodyChain
	for _, to := range []string{"clinic", "reviewer"} {
		if err := c.Append(Event{Artifact: a, Payload: payload, From: "doctor", To: to, At: at}); err != nil {
			t.Fatal(err)
		}
	}
	payload[0] = 'X'
	snapshot := c.Events()
	snapshot[0].Payload[0] = 'Y'
	if i, err := c.Verify(); i != -1 || err != nil {
		t.Fatalf("snapshot mutated chain: %d %v", i, err)
	}
	c.events[1].Artifact.Actor = "altered"
	if i, err := c.Verify(); i != 1 || err == nil {
		t.Fatalf("metadata tampering: %d %v", i, err)
	}
	c.events[1].Artifact.Actor = "doctor"
	c.events[0].Payload[0] = 'Z'
	if i, err := c.Verify(); i != 0 || err == nil {
		t.Fatalf("payload tampering: %d %v", i, err)
	}
}
