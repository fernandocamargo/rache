// Package submitfiling queues filings under an active employer grant.
package submitfiling

import (
	"context"
	"errors"
	"strings"

	"github.com/everything-dies/mechanization-takes-command/factory"
	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/everything-dies/mechanization-takes-command/store"
	"github.com/fernandocamargo/rache/lib/authority"
	"github.com/fernandocamargo/rache/lib/evidence"
	"github.com/fernandocamargo/rache/store/tables"
)

type Input struct {
	CaseID    string `path:"id"`
	EventCode string `json:"event_code"`
}
type Output struct {
	ID        string `json:"id"`
	CaseID    string `json:"case_id"`
	GrantID   string `json:"grant_id"`
	EventCode string `json:"event_code"`
	Status    string `json:"status"`
}

func Validate(input Input) error {
	for _, field := range []struct{ name, value string }{{"case_id", input.CaseID}, {"event_code", input.EventCode}} {
		if strings.TrimSpace(field.value) == "" {
			return platform.FieldError{Field: field.name, Message: "is required"}
		}
	}
	return nil
}
func Authorize(caller platform.Identity, _ Input) error {
	if strings.TrimSpace(caller.UserID) == "" {
		return factory.Forbidden("caller required")
	}
	return nil
}
func CheckAccess(ctx context.Context, env factory.ReadEnv, caller platform.Identity, req factory.AccessRequest) (factory.AccessDecision, error) {
	denied := factory.AccessDecision{Policy: "employer-authority", ReasonCode: "missing_case"}
	parts := strings.Split(req.Target, "/")
	if len(parts) != 4 || parts[1] != "cases" || parts[2] == "" || parts[3] != "filings" || env.Tx == nil {
		return denied, nil
	}
	c, err := tables.SstCases.Get(ctx, env.Tx, parts[2])
	if errors.Is(err, platform.ErrNotFound) {
		return denied, nil
	}
	if err != nil {
		return factory.AccessDecision{}, err
	}
	grants, err := tables.AuthorityGrants.Find(ctx, env.Tx, store.All(tables.AuthorityGrants.C.EmployerCnpj.Is(c.EmployerCnpj), tables.AuthorityGrants.C.GranteeActor.Is(caller.UserID), tables.AuthorityGrants.C.Scope.Is("esocial_filing"), tables.AuthorityGrants.C.Status.Is("active")))
	if err != nil {
		return factory.AccessDecision{}, err
	}
	for _, grant := range grants {
		if d := authority.ActiveGrant(grant, caller.UserID, c.EmployerCnpj, "esocial_filing"); d.Allowed {
			return factory.AccessDecision{Allowed: true, Policy: "employer-authority", GrantRef: d.GrantID}, nil
		}
	}
	return factory.AccessDecision{Policy: "employer-authority", ReasonCode: "authority_revoked"}, nil
}
func Same(input Input) any { return input }
func Steps(ctx context.Context, env factory.Env, input Input) (Output, error) {
	c, err := tables.SstCases.Get(ctx, env.Tx, input.CaseID)
	if err != nil {
		return Output{}, err
	}
	grants, err := tables.AuthorityGrants.Find(ctx, env.Tx, store.All(tables.AuthorityGrants.C.EmployerCnpj.Is(c.EmployerCnpj), tables.AuthorityGrants.C.GranteeActor.Is(env.Caller.UserID), tables.AuthorityGrants.C.Scope.Is("esocial_filing"), tables.AuthorityGrants.C.Status.Is("active")))
	if err != nil {
		return Output{}, err
	}
	for _, candidate := range grants {
		grant, err := tables.AuthorityGrants.GetForUpdate(ctx, env.Tx, candidate.ID)
		if err != nil {
			return Output{}, err
		}
		if !authority.ActiveGrant(grant, env.Caller.UserID, c.EmployerCnpj, "esocial_filing").Allowed {
			continue
		}
		row := tables.EsocialFiling{ID: env.NewID(), CaseID: c.ID, GrantID: grant.ID, EventCode: input.EventCode, Status: "queued"}
		row.CreatedAt.Time, row.CreatedAt.Valid = env.Clock.Now(), true
		if _, err := tables.EsocialFilings.Put(ctx, env.Tx, row, platform.Absent); err != nil {
			return Output{}, err
		}
		if err := evidence.Record(ctx, env, c.ID, "filing_queued", row.ID); err != nil {
			return Output{}, err
		}
		return Output{ID: row.ID, CaseID: row.CaseID, GrantID: row.GrantID, EventCode: row.EventCode, Status: row.Status}, nil
	}
	return Output{}, factory.Forbidden("no active filing authority")
}
