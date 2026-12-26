package db_test

import (
	"testing"
	"time"

	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// Test 62: nobody else's cart or order decides what came after my last cart.
func TestCountPurchaseAfterLastCartAmongOthers(t *testing.T) {
	f := newFixture(t)
	b := customer{
		noSMS:  true,
		carts:  []time.Time{daysAgo(8, 12, 0, 0)},
		orders: []order{{daysAgo(5, 12, 0, 0), 500}},
	}
	for name, cartOfA := range map[string]time.Time{
		"a) A's cart is the oldest": daysAgo(10, 12, 0, 0),
		"b) A's cart is the newest": daysAgo(1, 12, 0, 0),
	} {
		f.only(t, customer{noEmail: true, carts: []time.Time{cartOfA}}, b)
		for op, want := range map[segment.Operator]db.ChannelCounts{
			segment.Yes: {Email: 1, Total: 1}, // only B
			segment.No:  {SMS: 1, Total: 1},   // only A
		} {
			if got := f.count(t, allOf(t, cond(segment.PurchasedAfterLastCart, op, nil))).Selected; got != want {
				t.Errorf("%s, %s: selected %+v, want %+v", name, op, got, want)
			}
		}
	}
}
