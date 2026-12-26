package db_test

import (
	"testing"
	"time"

	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// Test 52: each person is judged by their own history. Both are in the database
// at once and permit different channels, so the counts tell who was selected.
func TestCountJudgesEveryoneByTheirOwnHistory(t *testing.T) {
	shopper := customer{
		noEmail: true,
		carts:   []time.Time{daysAgo(10, 12, 0, 0)},
		orders:  []order{{daysAgo(5, 12, 0, 0), 500}},
	}
	f := newFixture(t, shopper, customer{noSMS: true})

	onlyShopper := db.ChannelCounts{SMS: 1, Total: 1}
	onlyOther := db.ChannelCounts{Email: 1, Total: 1}
	nobody := db.ChannelCounts{}
	n := func(v int) segment.Number { return segment.Number(v) }

	for _, c := range []struct {
		field segment.Field
		op    segment.Operator
		value segment.Value
		want  db.ChannelCounts
	}{
		{segment.CartAdded, segment.InLastDays, n(30), onlyShopper},
		{segment.CartAdded, segment.NotInLastDays, n(30), onlyOther},
		{segment.CartAdded, segment.Ever, nil, onlyShopper},
		{segment.CartAdded, segment.Never, nil, onlyOther},
		{segment.Purchased, segment.InLastDays, n(30), onlyShopper},
		{segment.Purchased, segment.NotInLastDays, n(30), onlyOther},
		{segment.PurchasedAfterLastCart, segment.Yes, nil, onlyShopper},
		{segment.PurchasedAfterLastCart, segment.No, nil, nobody},
		{segment.OrderCount, segment.Greater, n(0), onlyShopper},
		{segment.OrderCount, segment.AtLeast, n(1), onlyShopper},
		{segment.OrderCount, segment.Less, n(1), onlyOther},
		{segment.OrderCount, segment.AtMost, n(0), onlyOther},
		{segment.OrderCount, segment.Equal, n(1), onlyShopper},
		{segment.TotalSpent, segment.Greater, n(0), onlyShopper},
		{segment.TotalSpent, segment.AtLeast, n(500), onlyShopper},
		{segment.TotalSpent, segment.Less, n(500), onlyOther},
		{segment.TotalSpent, segment.AtMost, n(0), onlyOther},
		{segment.TotalSpent, segment.Equal, n(500), onlyShopper},
	} {
		if got := f.count(t, allOf(t, cond(c.field, c.op, c.value))).Selected; got != c.want {
			t.Errorf("%s %s %v: selected %+v, want %+v", c.field, c.op, c.value, got, c.want)
		}
	}
}
