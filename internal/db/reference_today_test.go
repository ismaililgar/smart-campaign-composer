package db_test

import (
	"testing"
	"time"

	"campaign-composer/internal/seed"
	"campaign-composer/internal/segment"
)

// Row 47: the reference itself, since the seed holds nothing after today.
func TestTheReferenceCountsNothingAfterTodayInTheLastNDays(t *testing.T) {
	const n = 30
	at := func(month time.Month, day, hour, minute, second int) time.Time {
		return time.Date(2026, month, day, hour, minute, second, 0, turkey)
	}
	for name, c := range map[string]struct {
		at     time.Time
		inside bool
	}{
		"the day before the first":     {at(time.February, 12, 23, 59, 59), false},
		"the start of the first day":   {at(time.February, 13, 0, 0, 0), true},
		"the last second of today":     {at(time.March, 15, 23, 59, 59), true},
		"the first second of tomorrow": {at(time.March, 16, 0, 0, 0), false},
		"next year":                    {at(time.March, 15+365, 12, 0, 0), false},
	} {
		p := seed.Person{
			City: "İzmir", RegisteredAt: c.at,
			CartAdditions: []time.Time{c.at},
			Orders:        []seed.Order{{OrderedAt: c.at, TotalKurus: 500}},
		}
		for _, f := range []segment.Field{segment.CartAdded, segment.Purchased, segment.Registered} {
			for op, want := range map[segment.Operator]bool{segment.InLastDays: c.inside, segment.NotInLastDays: !c.inside} {
				if got := meant(cond(f, op, segment.Number(n)), p); got != want {
					t.Errorf("%s: %s %s = %v, want %v", name, f, op, got, want)
				}
			}
		}
		for f, counted := range map[segment.Field]int64{
			segment.OrderCount: 1, segment.CartCount: 1, segment.TotalSpent: 500, segment.LargestOrder: 500,
		} {
			if !c.inside {
				counted = 0
			}
			total, days := cond(f, segment.Equal, segment.Number(counted)), n
			total.LastDays = &days
			if !meant(total, p) {
				t.Errorf("%s: %s in the last %d days is not %d", name, f, n, counted)
			}
		}
	}
}
