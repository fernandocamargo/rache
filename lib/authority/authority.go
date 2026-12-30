// Package authority evaluates grants without side effects.
package authority

import "github.com/fernandocamargo/rache/store/tables"

type Decision struct {
	Allowed bool
	GrantID string
}

func ActiveGrant(grant tables.AuthorityGrant, actor, employer, scope string) Decision {
	allowed := grant.Status == "active" && !grant.RevokedAt.Valid && grant.GranteeActor == actor && grant.EmployerCnpj == employer && grant.Scope == scope
	if !allowed {
		return Decision{}
	}
	return Decision{Allowed: true, GrantID: grant.ID}
}
