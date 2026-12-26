package db_test

import (
	"testing"
	"time"

	"campaign-composer/internal/segment"
)

// adding returns a customer with n cart additions, 100 days ago.
func adding(n int) customer {
	var c customer
	for range n {
		c.carts = append(c.carts, daysAgo(100, 12, 0, 0))
	}
	return c
}

// Test 59.
func TestCountCartCountThreshold(t *testing.T) {
	f := newFixture(t)
	for i, carts := range []int{2, 3, 4} {
		person := adding(carts)
		person.orders = ordering(5).orders // orders must not be counted or multiply
		f.only(t, person)
		for op, want := range operatorCases {
			got := f.count(t, allOf(t, cond(segment.CartCount, op, segment.Number(3)))).Selected.Total
			if got != want[i] {
				t.Errorf("%d cart additions, %s 3: %d, want %d", carts, op, got, want[i])
			}
		}
	}
	f.only(t, ordering(2))
	if got := f.count(t, allOf(t, cond(segment.CartCount, segment.Equal, segment.Number(0)))).Selected.Total; got != 1 {
		t.Errorf("never added: not 0")
	}
}

// Test 59: both kinds of period.
func TestCountCartCountInAPeriod(t *testing.T) {
	f := newFixture(t, customer{carts: []time.Time{
		november(1, 0, 0, -1), november(1, 0, 0, 0), november(30, 23, 59, 59), november(31, 0, 0, 0),
		daysAgo(7, 0, 0, -1), daysAgo(7, 0, 0, 0),
	}})
	week := 7
	for name, c := range map[string]segment.Condition{
		"last 7 days": {Field: segment.CartCount, Operator: segment.Equal, Value: segment.Number(1), LastDays: &week},
		"November": {Field: segment.CartCount, Operator: segment.Equal, Value: segment.Number(2),
			Dates: &segment.DateRange{From: novemberDay(1), To: novemberDay(30)}},
	} {
		if got := f.count(t, allOf(t, c)).Selected.Total; got != 1 {
			t.Errorf("%s: not %d", name, c.Value)
		}
	}
}
