// Package casetimeline maintains the filing lifecycle view.
package casetimeline

import "time"

type Event struct {
	CaseID        string    `json:"case_id"`
	FilingID      string    `json:"filing_id"`
	Status        string    `json:"status"`
	ProtocolRef   string    `json:"protocol_ref"`
	LastEventKind string    `json:"last_event_kind"`
	UpdatedAt     time.Time `json:"updated_at"`
	Sequence      int64     `json:"sequence"`
}
type View struct {
	CaseID        string    `json:"case_id"`
	FilingID      string    `json:"filing_id"`
	Status        string    `json:"status"`
	ProtocolRef   string    `json:"protocol_ref"`
	LastEventKind string    `json:"last_event_kind"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func Order(event Event) (string, int64) { return event.CaseID, event.Sequence }
func Project(_ View, event Event) (View, error) {
	return View{event.CaseID, event.FilingID, event.Status, event.ProtocolRef, event.LastEventKind, event.UpdatedAt}, nil
}
