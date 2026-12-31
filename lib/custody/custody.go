// Package custody records content-addressed artifacts and linked transfer events.
package custody

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type ArtifactEnvelope struct {
	ArtifactID, TenantID, ContentType, SHA256 string
	CapturedAt                                time.Time
	Actor, DataClass                          string
}
type Event struct {
	Artifact            ArtifactEnvelope
	Payload             []byte
	From, To            string
	At                  time.Time
	PrevHash, EventHash string
}
type CustodyChain struct{ events []Event }

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func NewArtifact(tenant, contentType, actor, dataClass string, capturedAt time.Time, data []byte) ArtifactEnvelope {
	hash := digest(data)
	return ArtifactEnvelope{ArtifactID: hash, TenantID: tenant, ContentType: contentType, SHA256: hash, CapturedAt: capturedAt, Actor: actor, DataClass: dataClass}
}
func eventHash(e Event) (string, error) {
	e.EventHash = ""
	b, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	return digest(b), nil
}
func (c *CustodyChain) Append(e Event) error {
	if _, err := c.Verify(); err != nil {
		return err
	}
	if len(c.events) > 0 {
		e.PrevHash = c.events[len(c.events)-1].EventHash
	} else {
		e.PrevHash = ""
	}
	e.Payload = append([]byte(nil), e.Payload...)
	hash, err := eventHash(e)
	if err != nil {
		return err
	}
	e.EventHash = hash
	c.events = append(c.events, e)
	if _, err = c.Verify(); err != nil {
		c.events = c.events[:len(c.events)-1]
		return err
	}
	return nil
}

// Verify returns the index of the first invalid event, or -1 on success.
func (c CustodyChain) Verify() (int, error) {
	prev := ""
	for i, e := range c.events {
		if e.PrevHash != prev || e.Artifact.ArtifactID != digest(e.Payload) || e.Artifact.SHA256 != digest(e.Payload) || e.Artifact.TenantID == "" || e.Artifact.ContentType == "" || e.Artifact.Actor == "" || e.Artifact.DataClass == "" || e.Artifact.CapturedAt.IsZero() || e.From == "" || e.To == "" || e.At.IsZero() {
			return i, errors.New("invalid custody event")
		}
		hash, err := eventHash(e)
		if err != nil {
			return i, err
		}
		if hash != e.EventHash {
			return i, errors.New("event hash mismatch")
		}
		prev = hash
	}
	return -1, nil
}

// Events returns a detached snapshot of the chain.
func (c CustodyChain) Events() []Event {
	events := append([]Event(nil), c.events...)
	for i := range events {
		events[i].Payload = append([]byte(nil), events[i].Payload...)
	}
	return events
}
