// Package escalatefiling records requests for restricted filing review.
package escalatefiling

import (
	"context"
	"strings"

	"github.com/everything-dies/mechanization-takes-command/factory"
	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/fernandocamargo/rache/store/tables"
)

type Input struct {
	FilingID string `json:"-" path:"id"`
}
type Output struct {
	ID       string `json:"id"`
	FilingID string `json:"filing_id"`
	CaseID   string `json:"case_id"`
	Status   string `json:"status"`
}

func Validate(input Input) error {
	if strings.TrimSpace(input.FilingID) == "" {
		return platform.FieldError{Field: "id", Message: "is required"}
	}
	return nil
}
func Authorize(caller platform.Identity, _ Input) error {
	if caller.UserID == "" {
		return factory.Forbidden("caller required")
	}
	return nil
}
func Same(input Input) any { return input }
func Steps(ctx context.Context, env factory.Env, input Input) (Output, error) {
	filing, err := tables.EsocialFilings.Get(ctx, env.Tx, input.FilingID)
	if err != nil {
		return Output{}, err
	}
	row := tables.CaseEvidenceEvent{ID: env.NewID(), CaseID: filing.CaseID, EventKind: "filing_escalated", Actor: env.Caller.Principal(), Detail: filing.ID}
	row.OccurredAt.Time, row.OccurredAt.Valid = env.Clock.Now(), true
	if _, err = tables.CaseEvidenceEvents.Put(ctx, env.Tx, row, platform.Absent); err != nil {
		return Output{}, err
	}
	return Output{ID: row.ID, FilingID: filing.ID, CaseID: filing.CaseID, Status: "review-requested"}, nil
}
