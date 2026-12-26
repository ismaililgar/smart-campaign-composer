package db_test

import (
	"testing"
	"time"

	"campaign-composer/internal/segment"
)

// Test 50: the boundary of "the last N days" holds for any N.
func TestCountLastDaysBoundaryForAnyNumberOfDays(t *testing.T) {
	f := newFixture(t)
	for _, field := range []struct {
		field  segment.Field
		person func(at time.Time) customer
	}{
		{segment.CartAdded, func(at time.Time) customer { return customer{carts: []time.Time{at}} }},
		{segment.Purchased, func(at time.Time) customer { return customer{orders: []order{{at, 100}}} }},
		{segment.Registered, func(at time.Time) customer { return customer{registered: at} }},
	} {
		for _, days := range []int{1, 7, 45, 400, 3650} {
			for _, c := range []struct {
				at time.Time
				in int // 1 if it is within the last days
			}{
				{daysAgo(days, 0, 0, 0), 1},
				{daysAgo(days, 0, 0, -1), 0},
			} {
				f.only(t, field.person(c.at))
				for op, want := range map[segment.Operator]int{segment.InLastDays: c.in, segment.NotInLastDays: 1 - c.in} {
					got := f.count(t, allOf(t, cond(field.field, op, segment.Number(days)))).Selected.Total
					if got != want {
						t.Errorf("%s %s %d, at %v: %d, want %d", field.field, op, days, c.at, got, want)
					}
				}
			}
		}
	}
}
