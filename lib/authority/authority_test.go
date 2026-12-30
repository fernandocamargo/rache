package authority

import (
	"testing"

	"github.com/fernandocamargo/rache/store/tables"
)

func TestActiveGrant(t *testing.T) {
	grant := tables.AuthorityGrant{ID: "grant", Status: "active", GranteeActor: "representative", EmployerCnpj: "synthetic-employer", Scope: "filing"}
	if got := ActiveGrant(grant, "representative", "synthetic-employer", "filing"); !got.Allowed || got.GrantID != "grant" {
		t.Fatalf("active grant: %+v", got)
	}
	for _, change := range []func(*tables.AuthorityGrant){
		func(g *tables.AuthorityGrant) { g.Status = "revoked" },
		func(g *tables.AuthorityGrant) { g.RevokedAt.Valid = true },
		func(g *tables.AuthorityGrant) { g.GranteeActor = "another" },
		func(g *tables.AuthorityGrant) { g.EmployerCnpj = "another" },
		func(g *tables.AuthorityGrant) { g.Scope = "another" },
	} {
		other := grant
		change(&other)
		if got := ActiveGrant(other, "representative", "synthetic-employer", "filing"); got.Allowed {
			t.Fatalf("unexpected authority: %+v", got)
		}
	}
}
