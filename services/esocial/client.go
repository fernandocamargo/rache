// Package esocial declares the injected filing service.
package esocial

import "context"

type TransmitRequest struct {
	Key       string
	FilingID  string
	EventCode string
}

type TransmitResult struct{ ProtocolRef string }
type PollResult struct{ Status string }

type ReconcileRequest struct {
	Key      string
	FilingID string
}
type ReconcileResponse struct {
	Outcome      string `json:"outcome"`
	ProtocolRef  string `json:"protocol_ref,omitempty"`
	ReceiptRef   string `json:"receipt_ref,omitempty"`
	RejectionRef string `json:"rejection_ref,omitempty"`
}

type Client interface {
	TransmitBatch(context.Context, TransmitRequest) (TransmitResult, error)
	QueryProtocol(context.Context, string) (PollResult, error)
	ReconcileAttempt(context.Context, ReconcileRequest) (ReconcileResponse, error)
}
