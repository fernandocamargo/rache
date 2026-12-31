package rules

import (
	"testing"
	"time"
)

func TestResolve(t *testing.T) {
	d := func(year int) time.Time { return time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC) }
	old := Rule{Key: "exam", Version: "1", Value: "old", EffectiveFrom: d(2020), EffectiveTo: d(2022)}
	current := Rule{Key: "exam", Version: "2", Value: "new", EffectiveFrom: d(2022)}
	local := Rule{Key: "exam", Jurisdiction: "municipality", Version: "1", Value: "local", EffectiveFrom: d(2021), EffectiveTo: d(2023)}
	r, err := New(old, current, local)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		at                 time.Time
		jurisdiction, want string
		ok                 bool
	}{{d(2019), "", "", false}, {d(2020), "", "old", true}, {d(2022), "", "new", true}, {d(2022), "municipality", "local", true}, {d(2023), "municipality", "new", true}} {
		got, ok := r.Resolve("exam", tt.at, tt.jurisdiction)
		if ok != tt.ok || got.Value != tt.want {
			t.Fatalf("%+v: %+v %v", tt, got, ok)
		}
	}
	if _, err := New(old, Rule{Key: "exam", Version: "overlap", EffectiveFrom: d(2021)}); err == nil {
		t.Fatal("overlap accepted")
	}
	if _, ok := BrazilSST().Resolve("esocial.s2220.deadline", d(2026), ""); !ok {
		t.Fatal("missing preset")
	}
}
