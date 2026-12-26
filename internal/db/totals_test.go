package db_test

import (
	"testing"
	"time"

	"campaign-composer/internal/db"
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

// Test 25: amounts are compared to the kuruş.
func TestCountTotalSpentThreshold(t *testing.T) {
	const threshold = 500_000
	f := newFixture(t)
	for i, kurus := range []int64{threshold - 1, threshold, threshold + 1} {
		f.only(t, customer{orders: []order{{daysAgo(100, 12, 0, 0), kurus}}})
		for op, want := range operatorCases {
			got := f.count(t, allOf(t, cond(segment.TotalSpent, op, segment.Number(threshold)))).Selected.Total
			if got != want[i] {
				t.Errorf("%d kuruş, %s %d: %d, want %d", kurus, op, threshold, got, want[i])
			}
		}
	}
}

// Test 28: someone who never ordered has ordered 0 times and spent 0.
func TestCountPersonWithoutOrders(t *testing.T) {
	f := newFixture(t, customer{})
	month := 30
	within := func(c segment.Condition) segment.Condition {
		c.LastDays = &month
		return c
	}
	noCount := cond(segment.OrderCount, segment.Equal, segment.Number(0))
	lessThanAKurus := cond(segment.TotalSpent, segment.Less, segment.Number(1))
	for name, c := range map[string]struct {
		condition segment.Condition
		want      int
	}{
		"ordered 0 times":            {noCount, 1},
		"ordered 0 times in 30 days": {within(noCount), 1},
		"spent under 1 kuruş":        {lessThanAKurus, 1},
		"spent under 1 in 30 days":   {within(lessThanAKurus), 1},
		"no purchase in 30 days":     {cond(segment.Purchased, segment.NotInLastDays, segment.Number(30)), 1},
		"purchase in 30 days":        {cond(segment.Purchased, segment.InLastDays, segment.Number(30)), 0},
		"ordered more than 0 times":  {cond(segment.OrderCount, segment.Greater, segment.Number(0)), 0},
	} {
		if got := f.count(t, allOf(t, c.condition)).Selected.Total; got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

// Test 27.
func TestCountDoesNotMultiplyOrdersByCartAdditions(t *testing.T) {
	at := daysAgo(10, 12, 0, 0)
	f := newFixture(t, customer{
		orders: []order{{at, 300}, {at, 200}},
		carts:  []time.Time{at, at, at},
	})
	rule := allOf(t,
		cond(segment.CartAdded, segment.InLastDays, segment.Number(30)),
		cond(segment.TotalSpent, segment.Equal, segment.Number(500)),
		cond(segment.OrderCount, segment.Equal, segment.Number(2)),
	)
	if got := f.count(t, rule).Selected; got != (db.ChannelCounts{SMS: 1, Email: 1, Total: 1}) {
		t.Errorf("selected %+v, want one person with two orders of 500 kuruş in all", got)
	}
}
