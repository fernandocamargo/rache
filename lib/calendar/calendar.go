// Package calendar calculates deadlines using caller-supplied dates.
package calendar

import "time"

// Calendar holds holiday dates in their own local calendar dates.
type Calendar struct {
	holidays map[string]bool
	brazil   bool
}

func New(holidays ...time.Time) Calendar {
	c := Calendar{holidays: make(map[string]bool, len(holidays))}
	for _, day := range holidays {
		c.holidays[day.Format("2006-01-02")] = true
	}
	return c
}

// Brazil includes recurring national fixed-date holidays and supplied local dates.
func Brazil(local ...time.Time) Calendar {
	c := New(local...)
	c.brazil = true
	return c
}

func (c Calendar) IsBusinessDay(t time.Time) bool {
	if t.Weekday() == time.Saturday || t.Weekday() == time.Sunday || c.holidays[t.Format("2006-01-02")] {
		return false
	}
	if c.brazil {
		switch t.Format("01-02") {
		case "01-01", "04-21", "05-01", "09-07", "10-12", "11-02", "11-15", "12-25":
			return false
		case "11-20":
			return t.Year() < 2024
		}
	}
	return true
}

// NextBusinessDay returns t if it is already a business day.
func (c Calendar) NextBusinessDay(t time.Time) time.Time {
	for !c.IsBusinessDay(t) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

// AddBusinessDays excludes the start date; negative days count backwards.
// A nil location uses the start time's location.
func (c Calendar) AddBusinessDays(start time.Time, days int, loc *time.Location) time.Time {
	if loc != nil {
		start = start.In(loc)
	}
	step := 1
	if days < 0 {
		step = -1
	}
	for days != 0 {
		start = start.AddDate(0, 0, step)
		if c.IsBusinessDay(start) {
			days -= step
		}
	}
	return start
}
