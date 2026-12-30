// Package showaso provides access to an occupational health conclusion.
package showaso

import (
	"context"
	"strings"

	"github.com/everything-dies/mechanization-takes-command/factory"
	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/everything-dies/mechanization-takes-command/store"
	"github.com/fernandocamargo/rache/lib/authority"
	"github.com/fernandocamargo/rache/store/tables"
)

type Input struct {
	ID string `json:"-" path:"id"`
}
type Output struct {
	FitForDuty bool `json:"fit_for_duty" mtc:"class=health_conclusion"`
}

func Validate(Input) error                     { return nil }
func Authorize(platform.Identity, Input) error { return nil }
func CheckAccess(ctx context.Context, env factory.ReadEnv, caller platform.Identity, req factory.AccessRequest) (factory.AccessDecision, error) {
	parts := strings.Split(req.Target, "/")
	if len(parts) != 4 || parts[1] != "cases" || parts[3] != "aso" {
		return factory.AccessDecision{}, nil
	}
	rows, err := tables.AsoCertificates.Find(ctx, env.Tx, tables.AsoCertificates.C.CaseID.Is(parts[2]), tables.AsoCertificates.C.SignedAt.Down())
	if err != nil {
		return factory.AccessDecision{}, err
	}
	if len(rows) == 0 {
		return factory.AccessDecision{}, nil
	}
	if caller.UserID == rows[0].WorkerActor || caller.Has("physician") {
		return factory.AccessDecision{Allowed: true, Policy: "certificate"}, nil
	}
	c, err := tables.SstCases.Get(ctx, env.Tx, parts[2])
	if err != nil {
		return factory.AccessDecision{}, err
	}
	grants, err := tables.AuthorityGrants.Find(ctx, env.Tx, store.All(tables.AuthorityGrants.C.GranteeActor.Is(caller.UserID), tables.AuthorityGrants.C.EmployerCnpj.Is(c.EmployerCnpj), tables.AuthorityGrants.C.Scope.Is("filing")))
	if err != nil {
		return factory.AccessDecision{}, err
	}
	for _, g := range grants {
		if d := authority.ActiveGrant(g, caller.UserID, c.EmployerCnpj, "filing"); d.Allowed {
			return factory.AccessDecision{Allowed: true, Policy: "grant", GrantRef: d.GrantID}, nil
		}
	}
	return factory.AccessDecision{Policy: "certificate"}, nil
}
func Steps(ctx context.Context, env factory.Env, input Input) (Output, error) {
	rows, err := tables.AsoCertificates.Find(ctx, env.Tx, tables.AsoCertificates.C.CaseID.Is(input.ID), tables.AsoCertificates.C.SignedAt.Down())
	if err != nil {
		return Output{}, err
	}
	if len(rows) == 0 {
		return Output{}, platform.ErrNotFound
	}
	return Output{FitForDuty: rows[0].FitForDuty}, nil
}
