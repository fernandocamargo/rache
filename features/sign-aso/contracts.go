// Package signaso signs occupational health certificates.
package signaso

import (
	"context"
	"strings"

	"github.com/everything-dies/mechanization-takes-command/factory"
	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/fernandocamargo/rache/lib/evidence"
	"github.com/fernandocamargo/rache/store/tables"
)

type Input struct {
	ID            string `json:"-" path:"id"`
	FitForDuty    bool   `json:"fit_for_duty"`
	ClinicalNotes string `json:"clinical_notes"`
	SignedByCRM   string `json:"signed_by_crm"`
}
type Output struct {
	ID string `json:"id"`
}

func Validate(input Input) error {
	if strings.TrimSpace(input.SignedByCRM) == "" {
		return platform.FieldError{Field: "signed_by_crm", Message: "is required"}
	}
	return nil
}
func Authorize(platform.Identity, Input) error { return nil }
func CheckAccess(_ context.Context, _ factory.ReadEnv, caller platform.Identity, _ factory.AccessRequest) (factory.AccessDecision, error) {
	return factory.AccessDecision{Allowed: caller.Has("physician"), Policy: "physician"}, nil
}
func Steps(ctx context.Context, env factory.Env, input Input) (Output, error) {
	c, err := tables.SstCases.Get(ctx, env.Tx, input.ID)
	if err != nil {
		return Output{}, err
	}
	row := tables.AsoCertificate{ID: env.NewID(), CaseID: c.ID, WorkerActor: c.WorkerActor, FitForDuty: input.FitForDuty, ClinicalNotes: input.ClinicalNotes, SignedByCrm: input.SignedByCRM}
	row.SignedAt.Time, row.SignedAt.Valid = env.Clock.Now(), true
	if _, err = tables.AsoCertificates.Put(ctx, env.Tx, row, platform.Absent); err != nil {
		return Output{}, err
	}
	if err = evidence.Record(ctx, env, c.ID, "aso_signed", row.ID); err != nil {
		return Output{}, err
	}
	return Output{ID: row.ID}, nil
}
