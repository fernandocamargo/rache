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

type Client interface {
	TransmitBatch(context.Context, TransmitRequest) (TransmitResult, error)
	QueryProtocol(context.Context, string) (PollResult, error)
}
