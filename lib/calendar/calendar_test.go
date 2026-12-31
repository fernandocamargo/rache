package calendar

import (
	"testing"
	"time"
)

func TestBusinessDays(t *testing.T) {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	date := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 10, 30, 0, 0, loc) }
	c := Brazil(date(2026, 4, 20))
	friday := date(2026, 4, 17)
	if got := c.AddBusinessDays(friday, 1, loc); !got.Equal(date(2026, 4, 22)) {
		t.Fatalf("forward: %v", got)
	}
	if got := c.AddBusinessDays(date(2026, 4, 22), -1, loc); !got.Equal(friday) {
		t.Fatalf("backward: %v", got)
	}
	if got := c.NextBusinessDay(date(2026, 4, 18)); !got.Equal(date(2026, 4, 22)) {
		t.Fatalf("next: %v", got)
	}
	if !c.IsBusinessDay(friday) || c.IsBusinessDay(date(2026, 4, 21)) {
		t.Fatal("holiday classification")
	}
	if got := c.AddBusinessDays(date(2026, 12, 31), 1, loc); !got.Equal(date(2027, 1, 4)) {
		t.Fatalf("new year: %v", got)
	}
	if got := c.AddBusinessDays(friday, 0, nil); !got.Equal(friday) {
		t.Fatalf("zero: %v", got)
	}
}
