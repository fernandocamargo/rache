// Package reconcileintent looks up an existing dispatch attempt.
package reconcileintent

import (
	"context"
	"strings"

	"github.com/everything-dies/mechanization-takes-command/factory"
	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/fernandocamargo/rache/app"
	"github.com/fernandocamargo/rache/services/esocial"
	"github.com/fernandocamargo/rache/store/tables"
)

type Input struct {
	RunID string `path:"runID" json:"-"`
}
type State struct {
	RunID, FilingID string
	Result          esocial.ReconcileResponse
}
type Output = esocial.ReconcileResponse
type runLink struct{ FilingID string }

func Validate(input Input) error {
	if strings.TrimSpace(input.RunID) == "" {
		return platform.FieldError{Field: "runID", Message: "is required"}
	}
	return nil
}
func Authorize(caller platform.Identity, _ Input) error {
	if caller.UserID == "" {
		return factory.Forbidden("caller required")
	}
	return nil
}
func Same(input Input) any { return input.RunID }
func Begin(ctx context.Context, env factory.Env, input Input) (State, error) {
	var link runLink
	if _, err := env.Tx.Get("dispatch_filing_runs", input.RunID, &link); err != nil {
		return State{}, err
	}
	if _, err := tables.EsocialFilings.Get(ctx, env.Tx, link.FilingID); err != nil {
		return State{}, err
	}
	return State{RunID: input.RunID, FilingID: link.FilingID}, nil
}
func StepLookup(ctx context.Context, services app.Services, _ string, state *State) error {
	if services.Esocial == nil {
		return platform.ErrUnavailable
	}
	result, err := services.Esocial.ReconcileAttempt(ctx, esocial.ReconcileRequest{Key: state.RunID + "/dispatch", FilingID: state.FilingID})
	if err != nil {
		return err
	}
	switch result.Outcome {
	case "authoritative-non-receipt", "found-protocol", "found-acceptance", "found-rejection":
	default:
		return platform.ErrUnavailable
	}
	state.Result = result
	return nil
}
func Finish(_ context.Context, _ factory.Env, _ string, state State) (Output, error) {
	return state.Result, nil
}
