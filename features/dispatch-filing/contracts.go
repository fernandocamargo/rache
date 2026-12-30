// Package dispatchfiling dispatches a queued filing under live authority.
package dispatchfiling

import (
	"context"
	"errors"
	"strings"

	"github.com/everything-dies/mechanization-takes-command/factory"
	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/fernandocamargo/rache/app"
	"github.com/fernandocamargo/rache/lib/authority"
	"github.com/fernandocamargo/rache/lib/evidence"
	"github.com/fernandocamargo/rache/services/esocial"
	"github.com/fernandocamargo/rache/store/tables"
)

type Input struct {
	FilingID string `path:"filingID" json:"-"`
}
type State struct{ CaseID, FilingID, GrantID, EventCode, ProtocolRef string }
type Result struct {
	ProtocolRef string `json:"protocol_ref"`
}
type runLink struct{ FilingID string }
type sequence struct{ Value int64 }

func Validate(input Input) error {
	if strings.TrimSpace(input.FilingID) == "" {
		return platform.FieldError{Field: "filingID", Message: "is required"}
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
func CheckAccess(ctx context.Context, env factory.ReadEnv, caller platform.Identity, req factory.AccessRequest) (factory.AccessDecision, error) {
	denied := factory.AccessDecision{Policy: "employer-authority", ReasonCode: "authority_revoked"}
	if env.Tx == nil {
		return denied, nil
	}
	parts := strings.Split(req.Target, "/")
	var filingID string
	if len(parts) == 4 && parts[1] == "filings" && parts[3] == "dispatch" {
		filingID = parts[2]
	} else if len(parts) == 3 && parts[1] == "filing-dispatches" {
		var link runLink
		if _, err := env.Tx.Get("dispatch_filing_runs", parts[2], &link); err != nil {
			if errors.Is(err, platform.ErrNotFound) {
				return denied, nil
			}
			return factory.AccessDecision{}, err
		}
		filingID = link.FilingID
	} else {
		return denied, nil
	}
	filing, err := tables.EsocialFilings.Get(ctx, env.Tx, filingID)
	if errors.Is(err, platform.ErrNotFound) {
		return denied, nil
	}
	if err != nil {
		return factory.AccessDecision{}, err
	}
	grant, err := tables.AuthorityGrants.Get(ctx, env.Tx, filing.GrantID)
	if errors.Is(err, platform.ErrNotFound) {
		return denied, nil
	}
	if err != nil {
		return factory.AccessDecision{}, err
	}
	c, err := tables.SstCases.Get(ctx, env.Tx, filing.CaseID)
	if errors.Is(err, platform.ErrNotFound) {
		return denied, nil
	}
	if err != nil {
		return factory.AccessDecision{}, err
	}
	if authority.ActiveGrant(grant, caller.UserID, c.EmployerCnpj, "esocial_filing").Allowed {
		return factory.AccessDecision{Allowed: true, Policy: "employer-authority", GrantRef: grant.ID}, nil
	}
	return denied, nil
}
func Begin(ctx context.Context, env factory.Env, id string, input Input) (State, error) {
	filing, err := tables.EsocialFilings.Get(ctx, env.Tx, input.FilingID)
	if err != nil {
		return State{}, err
	}
	grant, err := tables.AuthorityGrants.Get(ctx, env.Tx, filing.GrantID)
	if err != nil {
		return State{}, err
	}
	c, err := tables.SstCases.Get(ctx, env.Tx, filing.CaseID)
	if err != nil {
		return State{}, err
	}
	if filing.Status != "queued" || !authority.ActiveGrant(grant, env.Caller.UserID, c.EmployerCnpj, "esocial_filing").Allowed {
		return State{}, factory.Forbidden("filing is not authorized for dispatch")
	}
	if _, err = env.Tx.Put("dispatch_filing_runs", id, runLink{FilingID: filing.ID}, platform.Absent); err != nil {
		return State{}, err
	}
	return State{CaseID: filing.CaseID, FilingID: filing.ID, GrantID: filing.GrantID, EventCode: filing.EventCode}, nil
}
func Revalidate(ctx context.Context, env factory.ReadEnv, state State) (factory.AccessDecision, error) {
	grant, err := tables.AuthorityGrants.Get(ctx, env.Tx, state.GrantID)
	if err != nil && !errors.Is(err, platform.ErrNotFound) {
		return factory.AccessDecision{}, err
	}
	if err == nil && grant.Status == "active" && !grant.RevokedAt.Valid {
		return factory.AccessDecision{Allowed: true, Policy: "employer-authority", GrantRef: state.GrantID}, nil
	}
	return factory.AccessDecision{Policy: "employer-authority", ReasonCode: "revoked_before_dispatch"}, nil
}
func Dispatch(ctx context.Context, services app.Services, key string, state *State) error {
	if services.Esocial == nil {
		return platform.ErrUnavailable
	}
	result, err := services.Esocial.TransmitBatch(ctx, esocial.TransmitRequest{Key: key, FilingID: state.FilingID, EventCode: state.EventCode})
	if err != nil {
		return err
	}
	if result.ProtocolRef == "" {
		return platform.ErrUnavailable
	}
	state.ProtocolRef = result.ProtocolRef
	return nil
}
func Poll(ctx context.Context, services app.Services, state State) (factory.PollOutcome[Result], error) {
	if services.Esocial == nil {
		return factory.PollOutcome[Result]{}, platform.ErrUnavailable
	}
	result, err := services.Esocial.QueryProtocol(ctx, state.ProtocolRef)
	if err != nil {
		return factory.PollOutcome[Result]{}, err
	}
	switch result.Status {
	case "pending":
		return factory.PollOutcome[Result]{Status: factory.PollPending}, nil
	case "accepted":
		return factory.PollOutcome[Result]{Status: factory.PollDone, Result: Result{ProtocolRef: state.ProtocolRef}}, nil
	case "rejected":
		return factory.PollOutcome[Result]{Status: factory.PollFailed, Reason: "filing_rejected"}, nil
	}
	return factory.PollOutcome[Result]{}, platform.ErrUnavailable
}
func OnPollDone(ctx context.Context, env factory.Env, state State, result Result) error {
	filing, err := tables.EsocialFilings.GetForUpdate(ctx, env.Tx, state.FilingID)
	if err != nil {
		return err
	}
	if filing.Status != "queued" {
		return factory.Conflict("filing cannot be accepted")
	}
	filing.Status = "accepted"
	filing.ProtocolRef = result.ProtocolRef
	if _, err = tables.EsocialFilings.Put(ctx, env.Tx, filing, filing.Version); err != nil {
		return err
	}
	if err = evidence.Record(ctx, env, filing.CaseID, "filing_accepted", filing.ID); err != nil {
		return err
	}
	var seq sequence
	version, err := env.Tx.Get("case_timeline_sequences", filing.CaseID, &seq)
	if errors.Is(err, platform.ErrNotFound) {
		version = platform.Absent
	} else if err != nil {
		return err
	}
	seq.Value++
	if _, err = env.Tx.Put("case_timeline_sequences", filing.CaseID, seq, version); err != nil {
		return err
	}
	return env.Publish("sst.filing.lifecycle", map[string]any{"case_id": filing.CaseID, "filing_id": filing.ID, "status": filing.Status, "protocol_ref": filing.ProtocolRef, "last_event_kind": "filing_accepted", "updated_at": env.Clock.Now(), "sequence": seq.Value})
}
