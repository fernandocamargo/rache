// Package showclinicalrecord provides physician access to clinical notes.
package showclinicalrecord

import (
	"context"

	"github.com/everything-dies/mechanization-takes-command/factory"
	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/fernandocamargo/rache/store/tables"
)

type Input struct {
	ID string `json:"-" path:"id"`
}
type Output struct {
	ClinicalNotes string `json:"clinical_notes" mtc:"class=clinical_detail"`
}

func Validate(Input) error                     { return nil }
func Authorize(platform.Identity, Input) error { return nil }
func CheckAccess(_ context.Context, _ factory.ReadEnv, caller platform.Identity, _ factory.AccessRequest) (factory.AccessDecision, error) {
	return factory.AccessDecision{Allowed: caller.Has("physician"), Policy: "physician"}, nil
}
func Steps(ctx context.Context, env factory.Env, input Input) (Output, error) {
	rows, err := tables.AsoCertificates.Find(ctx, env.Tx, tables.AsoCertificates.C.CaseID.Is(input.ID), tables.AsoCertificates.C.SignedAt.Down())
	if err != nil {
		return Output{}, err
	}
	if len(rows) == 0 {
		return Output{}, platform.ErrNotFound
	}
	return Output{ClinicalNotes: rows[0].ClinicalNotes}, nil
}
