package db_test

import (
	"testing"
	"time"

	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// Test 52 for the fields and operators added after it.
func TestCountJudgesDatesLargestOrderAndCartCountByOwnHistory(t *testing.T) {
	shopper := customer{
		noEmail: true,
		carts:   []time.Time{november(10, 12, 0, 0)},
		orders:  []order{{november(20, 12, 0, 0), 500}},
	}
	f := newFixture(t, shopper, customer{noSMS: true})

	onlyShopper := db.ChannelCounts{SMS: 1, Total: 1}
	onlyOther := db.ChannelCounts{Email: 1, Total: 1}
	inNovember := segment.DateRange{From: novemberDay(1), To: novemberDay(30)}
	days := 200
	total := func(field segment.Field, op segment.Operator, v int) segment.Condition {
		return segment.Condition{Field: field, Operator: op, Value: segment.Number(v)}
	}
	dated := func(c segment.Condition) segment.Condition { c.Dates = &inNovember; return c }
	recent := func(c segment.Condition) segment.Condition { c.LastDays = &days; return c }

	cases := []struct {
		condition segment.Condition
		want      db.ChannelCounts
	}{
		{cond(segment.CartAdded, segment.InDates, inNovember), onlyShopper},
		{cond(segment.CartAdded, segment.NotInDates, inNovember), onlyOther},
		{cond(segment.Purchased, segment.InDates, inNovember), onlyShopper},
		{cond(segment.Purchased, segment.NotInDates, inNovember), onlyOther},
		{dated(total(segment.OrderCount, segment.Equal, 1)), onlyShopper},
		{dated(total(segment.TotalSpent, segment.Equal, 500)), onlyShopper},
		{dated(total(segment.LargestOrder, segment.Equal, 500)), onlyShopper},
		{dated(total(segment.CartCount, segment.Equal, 1)), onlyShopper},
		{recent(total(segment.CartCount, segment.Equal, 1)), onlyShopper},
		{recent(total(segment.LargestOrder, segment.Equal, 500)), onlyShopper},
	}
	for _, field := range []struct {
		name  segment.Field
		value int
	}{{segment.LargestOrder, 500}, {segment.CartCount, 1}} {
		for op, want := range map[segment.Operator][2]db.ChannelCounts{
			// the condition compares with the shopper's value, or with 0
			segment.Greater: {{}, onlyShopper},
			segment.AtLeast: {onlyShopper, {SMS: 1, Email: 1, Total: 2}},
			segment.Less:    {onlyOther, {}},
			segment.AtMost:  {{SMS: 1, Email: 1, Total: 2}, onlyOther},
			segment.Equal:   {onlyShopper, onlyOther},
		} {
			for i, v := range []int{field.value, 0} {
				cases = append(cases, struct {
					condition segment.Condition
					want      db.ChannelCounts
				}{total(field.name, op, v), want[i]})
			}
		}
	}
	for _, c := range cases {
		if got := f.count(t, allOf(t, c.condition)).Selected; got != c.want {
			t.Errorf("%s %s %v: selected %+v, want %+v", c.condition.Field, c.condition.Operator, c.condition.Value, got, c.want)
		}
	}
}
