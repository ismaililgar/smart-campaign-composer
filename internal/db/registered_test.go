package db_test

import (
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// Test 32: the named day is included on both sides.
func TestCountRegistrationDate(t *testing.T) {
	day := calendar.Date{Year: 2026, Month: time.March, Day: 1} // 14 days ago
	f := newFixture(t)
	for _, c := range []struct {
		name          string
		at            time.Time
		after, before int
	}{
		{"the day before", daysAgo(15, 23, 59, 59), 0, 1},
		{"first second of the day", daysAgo(14, 0, 0, 0), 1, 1},
		{"last second of the day", daysAgo(14, 23, 59, 59), 1, 1},
		{"the day after", daysAgo(13, 0, 0, 0), 1, 0},
	} {
		f.only(t, customer{registered: c.at})
		for op, want := range map[segment.Operator]int{segment.OnOrAfter: c.after, segment.OnOrBefore: c.before} {
			got := f.count(t, allOf(t, cond(segment.Registered, op, day))).Selected.Total
			if got != want {
				t.Errorf("%s, %s: %d, want %d", c.name, op, got, want)
			}
		}
	}
}
