// Package cases contains pure delegated-filing journey decisions.
package cases

import (
	"crypto/sha256"
	"encoding/json"
	"time"
)

type CaseState string

const (
	Start             CaseState = "start"
	CaseOpen          CaseState = "case-open"
	AuthorityGranted  CaseState = "authority-granted"
	Signed            CaseState = "signed"
	Queued            CaseState = "queued"
	Revoked           CaseState = "revoked"
	CertificateViewed CaseState = "certificate-viewed"
	HandedOff         CaseState = "handed-off"
	Dispatched        CaseState = "dispatched"
	TimelineUpdated   CaseState = "timeline-updated"
)

// CanTransition follows the declared journey edges, including terminal states.
func CanTransition(from, to CaseState) bool {
	switch from {
	case Start:
		return to == CaseOpen
	case CaseOpen:
		return to == AuthorityGranted
	case AuthorityGranted:
		return to == Signed
	case Signed:
		return to == Queued
	case Queued:
		return to == Revoked || to == Dispatched
	case Revoked:
		return to == CertificateViewed
	case CertificateViewed:
		return to == HandedOff
	case Dispatched:
		return to == TimelineUpdated
	default:
		return false
	}
}

type HandoffAck struct {
	CaseID         string    `json:"caseId"`
	From           string    `json:"from"`
	To             string    `json:"to"`
	AcknowledgedAt time.Time `json:"acknowledgedAt"`
}

// Digest identifies the acknowledgement using its JSON representation.
func (a HandoffAck) Digest() ([sha256.Size]byte, error) {
	b, err := json.Marshal(a)
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(b), nil
}

type EscalationReason string

const (
	AuthorityRevoked      EscalationReason = "authority-revoked"
	DeadlineMissed        EscalationReason = "deadline-missed"
	HandoffUnacknowledged EscalationReason = "handoff-unacknowledged"
)
