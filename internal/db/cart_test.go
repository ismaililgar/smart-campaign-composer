package db_test

import (
	"testing"
	"time"

	"campaign-composer/internal/segment"
)

// Test 29: the two readings of "added to the cart but did not buy" differ for
// someone who ordered 20 days ago and filled a cart 5 days ago.
func TestCountTwoReadingsOfAnAbandonedCart(t *testing.T) {
	f := newFixture(t, customer{
		orders: []order{{daysAgo(20, 12, 0, 0), 100}},
		carts:  []time.Time{daysAgo(5, 12, 0, 0)},
	})
	month := segment.Number(30)
	recentCart := cond(segment.CartAdded, segment.InLastDays, month)

	noOrderThisMonth := allOf(t, recentCart, cond(segment.Purchased, segment.NotInLastDays, month))
	if got := f.count(t, noOrderThisMonth).Selected.Total; got != 0 {
		t.Errorf("no order in 30 days: %d, want 0", got)
	}
	noOrderSinceCart := allOf(t, recentCart, cond(segment.PurchasedAfterLastCart, segment.No, nil))
	if got := f.count(t, noOrderSinceCart).Selected.Total; got != 1 {
		t.Errorf("no order since the last cart: %d, want 1", got)
	}
}

// Test 30.
func TestCountPurchaseAfterLastCart(t *testing.T) {
	cart, later := daysAgo(10, 12, 0, 0), daysAgo(5, 12, 0, 0)
	bought := func(at time.Time) []order { return []order{{at, 100}} }
	f := newFixture(t)
	for _, c := range []struct {
		name    string
		person  customer
		yes, no int
	}{
		{"order after the cart", customer{carts: []time.Time{cart}, orders: bought(later)}, 1, 0},
		{"order at the same instant", customer{carts: []time.Time{cart}, orders: bought(cart)}, 0, 1},
		{"order between two carts", customer{carts: []time.Time{daysAgo(20, 0, 0, 0), later}, orders: bought(cart)}, 0, 1},
		{"order but no cart", customer{orders: bought(later)}, 0, 0},
		{"neither", customer{}, 0, 0},
	} {
		f.only(t, c.person)
		for op, want := range map[segment.Operator]int{segment.Yes: c.yes, segment.No: c.no} {
			got := f.count(t, allOf(t, cond(segment.PurchasedAfterLastCart, op, nil))).Selected.Total
			if got != want {
				t.Errorf("%s, %s: %d, want %d", c.name, op, got, want)
			}
		}
	}
}
