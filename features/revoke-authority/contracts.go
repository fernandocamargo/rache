// Package revokeauthority revokes grants and holds queued filings.
package revokeauthority

import (
	"context"

	"github.com/everything-dies/mechanization-takes-command/factory"
	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/everything-dies/mechanization-takes-command/store"
	"github.com/fernandocamargo/rache/lib/evidence"
	"github.com/fernandocamargo/rache/store/tables"
)

type Input struct {
	ID string `json:"-" path:"id"`
}
type Output struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func Validate(Input) error { return nil }
func Authorize(caller platform.Identity, _ Input) error {
	if !caller.Has("authority_admin") {
		return factory.Forbidden("authority administration required")
	}
	return nil
}
func Same(input Input) any { return input.ID }
func Steps(ctx context.Context, env factory.Env, input Input) (Output, error) {
	grant, err := tables.AuthorityGrants.GetForUpdate(ctx, env.Tx, input.ID)
	if err != nil {
		return Output{}, err
	}
	if grant.Status != "revoked" {
		grant.Status = "revoked"
		grant.RevokedAt.Time, grant.RevokedAt.Valid = env.Clock.Now(), true
		if _, err = tables.AuthorityGrants.Put(ctx, env.Tx, grant, grant.Version); err != nil {
			return Output{}, err
		}
	}
	filings, err := tables.EsocialFilings.Find(ctx, env.Tx, store.All(tables.EsocialFilings.C.GrantID.Is(grant.ID), tables.EsocialFilings.C.Status.Is("queued")))
	if err != nil {
		return Output{}, err
	}
	for _, filing := range filings {
		filing.Status = "held_revoked"
		if _, err = tables.EsocialFilings.Put(ctx, env.Tx, filing, filing.Version); err != nil {
			return Output{}, err
		}
		if err = evidence.Record(ctx, env, filing.CaseID, "filing_held_revoked", filing.ID); err != nil {
			return Output{}, err
		}
	}
	return Output{ID: grant.ID, Status: grant.Status}, nil
}
