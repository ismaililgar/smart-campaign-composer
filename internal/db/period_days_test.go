package db_test

import (
	"testing"
	"time"

	"campaign-composer/internal/segment"
)

// Test 51: a period of any length starts where "the last N days" does.
func TestCountPeriodBoundaryForAnyNumberOfDays(t *testing.T) {
	f := newFixture(t)
	for _, days := range []int{1, 7, 90, 400} {
		for _, c := range []struct {
			at   time.Time
			want int
		}{
			{daysAgo(days, 0, 0, 0), 1},
			{daysAgo(days, 0, 0, -1), 0},
		} {
			f.only(t, customer{orders: []order{{c.at, 500}}})
			for _, condition := range []segment.Condition{
				inLast(days, segment.OrderCount, segment.Equal, 1),
				inLast(days, segment.TotalSpent, segment.Equal, 500),
			} {
				if got := f.count(t, allOf(t, condition)).Selected.Total; got != c.want {
					t.Errorf("%s, %d days, at %v: %d, want %d", condition.Field, days, c.at, got, c.want)
				}
			}
		}
	}
}
