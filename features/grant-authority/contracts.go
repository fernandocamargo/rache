// Package grantauthority creates a grant.
package grantauthority

import (
	"context"
	"strings"

	"github.com/everything-dies/mechanization-takes-command/factory"
	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/fernandocamargo/rache/store/tables"
)

type Input struct {
	EmployerCNPJ string `json:"employer_cnpj"`
	GranteeActor string `json:"grantee_actor"`
	Scope        string `json:"scope"`
}
type Output struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func Validate(input Input) error {
	for _, field := range []struct{ name, value string }{{"employer_cnpj", input.EmployerCNPJ}, {"grantee_actor", input.GranteeActor}, {"scope", input.Scope}} {
		if strings.TrimSpace(field.value) == "" {
			return platform.FieldError{Field: field.name, Message: "is required"}
		}
	}
	return nil
}
func Authorize(caller platform.Identity, _ Input) error {
	if !caller.Has("authority_admin") {
		return factory.Forbidden("authority administration required")
	}
	return nil
}
func Steps(ctx context.Context, env factory.Env, input Input) (Output, error) {
	row := tables.AuthorityGrant{ID: env.NewID(), EmployerCnpj: input.EmployerCNPJ, GranteeActor: input.GranteeActor, Scope: input.Scope, Status: "active"}
	row.CreatedAt.Time, row.CreatedAt.Valid = env.Clock.Now(), true
	if _, err := tables.AuthorityGrants.Put(ctx, env.Tx, row, platform.Absent); err != nil {
		return Output{}, err
	}
	return Output{ID: row.ID, Status: row.Status}, nil
}
