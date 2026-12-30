// Package opencase opens an occupational health case.
package opencase

import (
	"context"
	"strings"

	"github.com/everything-dies/mechanization-takes-command/factory"
	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/fernandocamargo/rache/lib/evidence"
	"github.com/fernandocamargo/rache/store/tables"
)

type Input struct {
	WorkerActor  string `json:"worker_actor"`
	EmployerCNPJ string `json:"employer_cnpj"`
	ExamType     string `json:"exam_type"`
}
type Output struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func Validate(input Input) error {
	for _, field := range []struct{ name, value string }{{"worker_actor", input.WorkerActor}, {"employer_cnpj", input.EmployerCNPJ}, {"exam_type", input.ExamType}} {
		if strings.TrimSpace(field.value) == "" {
			return platform.FieldError{Field: field.name, Message: "is required"}
		}
	}
	return nil
}
func Authorize(platform.Identity, Input) error { return nil }
func Steps(ctx context.Context, env factory.Env, input Input) (Output, error) {
	row := tables.SstCase{ID: env.NewID(), WorkerActor: input.WorkerActor, EmployerCnpj: input.EmployerCNPJ, ExamType: input.ExamType, Status: "open", JourneyID: "delegated-filing", JourneyVersion: "1.0.0"}
	row.CreatedAt.Time, row.CreatedAt.Valid = env.Clock.Now(), true
	if _, err := tables.SstCases.Put(ctx, env.Tx, row, platform.Absent); err != nil {
		return Output{}, err
	}
	if err := evidence.Record(ctx, env, row.ID, "case_opened", ""); err != nil {
		return Output{}, err
	}
	return Output{ID: row.ID, Status: row.Status}, nil
}
