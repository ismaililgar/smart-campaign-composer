package db_test

import (
	"testing"

	"campaign-composer/internal/segment"
)

// operatorCases says, for a value below, at and above the threshold, whether
// each comparison matches.
var operatorCases = map[segment.Operator][3]int{
	segment.Greater: {0, 0, 1},
	segment.AtLeast: {0, 1, 1},
	segment.Less:    {1, 0, 0},
	segment.AtMost:  {1, 1, 0},
	segment.Equal:   {0, 1, 0},
}

// ordering returns a customer with one order of 100 kuruş per n.
func ordering(n int) customer {
	var c customer
	for range n {
		c.orders = append(c.orders, order{daysAgo(100, 12, 0, 0), 100})
	}
	return c
}

// Test 26.
func TestCountOrderCountThreshold(t *testing.T) {
	f := newFixture(t)
	for i, orders := range []int{2, 3, 4} {
		f.only(t, ordering(orders))
		for op, want := range operatorCases {
			got := f.count(t, allOf(t, cond(segment.OrderCount, op, segment.Number(3)))).Selected.Total
			if got != want[i] {
				t.Errorf("%d orders, %s 3: %d, want %d", orders, op, got, want[i])
			}
		}
	}
}
