// Package evidence appends case history within the caller's transaction.
package evidence

import (
	"context"

	"github.com/everything-dies/mechanization-takes-command/factory"
	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/fernandocamargo/rache/store/tables"
)

func Record(ctx context.Context, env factory.Env, caseID, kind, detail string) error {
	row := tables.CaseEvidenceEvent{ID: env.NewID(), CaseID: caseID, EventKind: kind, Actor: env.Caller.Principal(), Detail: detail}
	row.OccurredAt.Time, row.OccurredAt.Valid = env.Clock.Now(), true
	_, err := tables.CaseEvidenceEvents.Put(ctx, env.Tx, row, platform.Absent)
	return err
}
