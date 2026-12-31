// Package rules resolves effective-dated rules without consulting a clock.
package rules

import (
	"errors"
	"time"
)

type Rule struct {
	Key, Jurisdiction, Version, Value string
	EffectiveFrom, EffectiveTo        time.Time
}

type Registry struct{ rules []Rule }

func New(rules ...Rule) (Registry, error) {
	for i, a := range rules {
		if a.Key == "" || a.Version == "" || a.EffectiveFrom.IsZero() || (!a.EffectiveTo.IsZero() && !a.EffectiveTo.After(a.EffectiveFrom)) {
			return Registry{}, errors.New("invalid rule")
		}
		for _, b := range rules[:i] {
			if a.Key == b.Key && a.Jurisdiction == b.Jurisdiction && (a.EffectiveTo.IsZero() || b.EffectiveFrom.Before(a.EffectiveTo)) && (b.EffectiveTo.IsZero() || a.EffectiveFrom.Before(b.EffectiveTo)) {
				return Registry{}, errors.New("overlapping rules")
			}
		}
	}
	return Registry{rules: append([]Rule(nil), rules...)}, nil
}

func (r Registry) Resolve(key string, at time.Time, jurisdiction string) (Rule, bool) {
	var best Rule
	found := false
	for _, v := range r.rules {
		if v.Key != key || (v.Jurisdiction != "" && v.Jurisdiction != jurisdiction) || at.Before(v.EffectiveFrom) || (!v.EffectiveTo.IsZero() && !at.Before(v.EffectiveTo)) {
			continue
		}
		if !found || (v.Jurisdiction != "" && best.Jurisdiction == "") || (v.Jurisdiction == best.Jurisdiction && v.EffectiveFrom.After(best.EffectiveFrom)) {
			best, found = v, true
		}
	}
	return best, found
}

// BrazilSST is a snapshot of selected general rules, not a complete compliance policy.
func BrazilSST() Registry {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	r, _ := New(
		Rule{Key: "nr7.periodic.other", Version: "2026", Value: "24 months", EffectiveFrom: from},
		Rule{Key: "nr7.periodic.risk-or-chronic", Version: "2026", Value: "12 months or less at physician discretion; hyperbaric exception applies", EffectiveFrom: from},
		Rule{Key: "esocial.s2220.deadline", Version: "2026", Value: "15th of month following ASO issuance; admission exams use admission date", EffectiveFrom: from},
	)
	return r
}
