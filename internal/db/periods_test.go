package db_test

import (
	"testing"
	"time"

	"campaign-composer/internal/segment"
)

func inLast(days int, f segment.Field, op segment.Operator, n int) segment.Condition {
	return segment.Condition{Field: f, Operator: op, Value: segment.Number(n), LastDays: &days}
}

// Test 38: 300.000 TL this month and 300.000 TL two months ago.
func TestCountSpendingInAPeriod(t *testing.T) {
	const tl = 100 // cents
	f := newFixture(t, customer{orders: []order{
		{daysAgo(10, 12, 0, 0), 300_000 * tl},
		{daysAgo(60, 12, 0, 0), 300_000 * tl},
	}})
	allTime := cond(segment.TotalSpent, segment.AtLeast, segment.Number(500_000*tl))
	if got := f.count(t, allOf(t, allTime)).Selected.Total; got != 1 {
		t.Errorf("all time: %d, want 1", got)
	}
	month := inLast(30, segment.TotalSpent, segment.AtLeast, 500_000*tl)
	if got := f.count(t, allOf(t, month)).Selected.Total; got != 0 {
		t.Errorf("last 30 days: %d, want 0", got)
	}
}

// Test 39: a period has the same first day as "in the last N days".
func TestCountPeriodBoundary(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		name string
		at   time.Time
		want int
	}{
		{"first instant of the 30th day", daysAgo(30, 0, 0, 0), 1},
		{"a second before it", daysAgo(30, 0, 0, -1), 0},
	} {
		f.only(t, customer{orders: []order{{c.at, 500}}})
		for _, condition := range []segment.Condition{
			inLast(30, segment.OrderCount, segment.Equal, 1),
			inLast(30, segment.TotalSpent, segment.Equal, 500),
		} {
			if got := f.count(t, allOf(t, condition)).Selected.Total; got != c.want {
				t.Errorf("%s, %s: %d, want %d", condition.Field, c.name, got, c.want)
			}
		}
	}
}
