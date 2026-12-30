package casetimeline

import (
	"testing"
	"time"
)

func TestProjectLifecycle(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	event := Event{CaseID: "case-synthetic", FilingID: "filing-synthetic", Status: "accepted", ProtocolRef: "synthetic-1", LastEventKind: "filing_accepted", UpdatedAt: at, Sequence: 2}
	key, sequence := Order(event)
	if key != event.CaseID || sequence != 2 {
		t.Fatalf("order: %q %d", key, sequence)
	}
	view, err := Project(View{Status: "queued"}, event)
	if err != nil || view != (View{CaseID: event.CaseID, FilingID: event.FilingID, Status: event.Status, ProtocolRef: event.ProtocolRef, LastEventKind: event.LastEventKind, UpdatedAt: at}) {
		t.Fatalf("projection: %+v, %v", view, err)
	}
}
