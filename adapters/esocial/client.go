// Package esocial defines the host-provided filing adapter.
package esocial

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/fernandocamargo/rache/services/esocial"
)

type TransmitRequest = esocial.TransmitRequest
type TransmitResult = esocial.TransmitResult
type PollResult = esocial.PollResult
type Client = esocial.Client
type ReconcileRequest = esocial.ReconcileRequest
type ReconcileResponse = esocial.ReconcileResponse

// SyntheticClient is a deterministic, in-memory adapter for tests and development.
type SyntheticClient struct {
	mu            sync.Mutex
	transmissions []TransmitRequest
	protocols     map[string]string
	keys          map[string]string
	requests      map[string]TransmitRequest
}

func (c *SyntheticClient) TransmitBatch(ctx context.Context, req TransmitRequest) (TransmitResult, error) {
	if err := ctx.Err(); err != nil {
		return TransmitResult{}, err
	}
	if req.Key == "" || req.FilingID == "" || req.EventCode == "" {
		return TransmitResult{}, errors.New("key, filing ID, and event code are required")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.transmissions = append(c.transmissions, req)
	if c.keys == nil {
		c.keys = make(map[string]string)
		c.protocols = make(map[string]string)
		c.requests = make(map[string]TransmitRequest)
	}
	if ref := c.keys[req.Key]; ref != "" {
		if c.requests[req.Key] != req {
			return TransmitResult{}, errors.New("key already used for a different request")
		}
		return TransmitResult{ProtocolRef: ref}, nil
	}
	ref := fmt.Sprintf("synthetic-%d", len(c.keys)+1)
	c.keys[req.Key] = ref
	c.requests[req.Key] = req
	c.protocols[ref] = "pending"
	return TransmitResult{ProtocolRef: ref}, nil
}

func (c *SyntheticClient) QueryProtocol(ctx context.Context, ref string) (PollResult, error) {
	if err := ctx.Err(); err != nil {
		return PollResult{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	status, ok := c.protocols[ref]
	if !ok {
		return PollResult{}, errors.New("unknown protocol")
	}
	return PollResult{Status: status}, nil
}

func (c *SyntheticClient) SetProtocolStatus(ref, status string) error {
	if status != "pending" && status != "accepted" && status != "rejected" {
		return errors.New("invalid protocol status")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.protocols[ref]; !ok {
		return errors.New("unknown protocol")
	}
	c.protocols[ref] = status
	return nil
}

func (c *SyntheticClient) TransmitCalls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.transmissions)
}

func (c *SyntheticClient) Transmissions() []TransmitRequest {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]TransmitRequest(nil), c.transmissions...)
}

func (c *SyntheticClient) ReconcileAttempt(ctx context.Context, req ReconcileRequest) (ReconcileResponse, error) {
	if err := ctx.Err(); err != nil {
		return ReconcileResponse{}, err
	}
	if req.Key == "" || req.FilingID == "" {
		return ReconcileResponse{}, errors.New("key and filing ID are required")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	ref := c.keys[req.Key]
	if ref == "" {
		return ReconcileResponse{Outcome: "authoritative-non-receipt"}, nil
	}
	if c.requests[req.Key].FilingID != req.FilingID {
		return ReconcileResponse{}, errors.New("key belongs to another filing")
	}
	result := ReconcileResponse{ProtocolRef: ref}
	switch c.protocols[ref] {
	case "pending":
		result.Outcome = "found-protocol"
	case "accepted":
		result.Outcome = "found-acceptance"
		result.ReceiptRef = ref
	case "rejected":
		result.Outcome = "found-rejection"
		result.RejectionRef = ref
	default:
		return ReconcileResponse{}, errors.New("invalid protocol status")
	}
	return result, nil
}
