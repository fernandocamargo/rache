package cases

import (
	"testing"
	"time"
)

func TestTransitionsAndDigest(t *testing.T) {
	edges := [][2]CaseState{{Start, CaseOpen}, {CaseOpen, AuthorityGranted}, {AuthorityGranted, Signed}, {Signed, Queued}, {Queued, Revoked}, {Queued, Dispatched}, {Revoked, CertificateViewed}, {CertificateViewed, HandedOff}, {Dispatched, TimelineUpdated}}
	states := []CaseState{Start, CaseOpen, AuthorityGranted, Signed, Queued, Revoked, CertificateViewed, HandedOff, Dispatched, TimelineUpdated, "invalid"}
	for _, from := range states {
		for _, to := range states {
			want := false
			for _, edge := range edges {
				if edge == [2]CaseState{from, to} {
					want = true
				}
			}
			if CanTransition(from, to) != want {
				t.Errorf("%s -> %s", from, to)
			}
		}
	}
	ack := HandoffAck{CaseID: "case", From: "physician", To: "accountant", AcknowledgedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	a, err := ack.Digest()
	if err != nil {
		t.Fatal(err)
	}
	b, err := ack.Digest()
	if err != nil || a != b {
		t.Fatal("digest not deterministic")
	}
	ack.To = "other"
	b, err = ack.Digest()
	if err != nil || a == b {
		t.Fatal("digest did not change")
	}
	ack.AcknowledgedAt = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := ack.Digest(); err == nil {
		t.Fatal("invalid timestamp accepted")
	}
}
