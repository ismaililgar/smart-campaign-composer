package db_test

import (
	"testing"
	"time"

	"campaign-composer/internal/segment"
)

// Test 48: ever and never look at every cart addition, however old.
func TestCountTimelessCartConditions(t *testing.T) {
	f := newFixture(t)
	added := customer{carts: []time.Time{daysAgo(400, 12, 0, 0)}}
	for _, c := range []struct {
		name      string
		person    customer
		condition segment.Condition
		want      int
	}{
		{"old cart, ever", added, cond(segment.CartAdded, segment.Ever, nil), 1},
		{"old cart, never", added, cond(segment.CartAdded, segment.Never, nil), 0},
		{"old cart, last 30 days", added, cond(segment.CartAdded, segment.InLastDays, segment.Number(30)), 0},
		{"old cart, last 399 days", added, cond(segment.CartAdded, segment.InLastDays, segment.Number(399)), 0},
		{"old cart, last 400 days", added, cond(segment.CartAdded, segment.InLastDays, segment.Number(400)), 1},
		{"no cart, ever", customer{}, cond(segment.CartAdded, segment.Ever, nil), 0},
		{"no cart, never", customer{}, cond(segment.CartAdded, segment.Never, nil), 1},
		{"no cart, not in last 45 days", customer{}, cond(segment.CartAdded, segment.NotInLastDays, segment.Number(45)), 1},
	} {
		f.only(t, c.person)
		if got := f.count(t, allOf(t, c.condition)).Selected.Total; got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}
