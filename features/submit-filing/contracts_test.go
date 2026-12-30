package submitfiling

import (
	"context"
	"testing"

	"github.com/everything-dies/mechanization-takes-command/factory"
	"github.com/everything-dies/mechanization-takes-command/platform"
)

func TestMissingTransactionDeniesAccess(t *testing.T) {
	decision, err := CheckAccess(context.Background(), factory.ReadEnv{}, platform.Identity{UserID: "representative"}, factory.AccessRequest{Target: "/cases/synthetic/filings"})
	if err != nil || decision.Allowed || decision.Policy != "employer-authority" || decision.ReasonCode != "missing_case" {
		t.Fatalf("missing transaction must deny access: %+v, %v", decision, err)
	}
}
