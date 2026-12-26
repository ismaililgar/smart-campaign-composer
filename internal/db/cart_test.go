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
