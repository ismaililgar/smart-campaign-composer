package segment_test

import (
	"slices"
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// One field, operator or allowed pair per line: a new one is only a new line.
var everyField = []segment.Field{
	segment.City,
	segment.CartAdded,
	segment.Purchased,
	segment.PurchasedAfterLastCart,
	segment.OrderCount,
	segment.TotalSpent,
	segment.Registered,
	segment.LargestOrder,
	segment.CartCount,
}

var everyOperator = []segment.Operator{
	segment.In,
	segment.NotIn,
	segment.InLastDays,
	segment.NotInLastDays,
	segment.Ever,
	segment.Never,
	segment.Yes,
	segment.No,
	segment.Greater,
	segment.AtLeast,
	segment.Less,
	segment.AtMost,
	segment.Equal,
	segment.OnOrAfter,
	segment.OnOrBefore,
	segment.InDates,
	segment.NotInDates,
}

var newYear = calendar.Date{Year: 2026, Month: time.January, Day: 1}

var sinceNewYear = segment.DateRange{From: &newYear}

// allowedPairs is the table of fields of the design, with a valid value each.
var allowedPairs = []segment.Condition{
	cond(segment.City, segment.In, segment.Cities{"İzmir"}),
	cond(segment.City, segment.NotIn, segment.Cities{"İzmir"}),
	cond(segment.CartAdded, segment.InLastDays, segment.Number(30)),
	cond(segment.CartAdded, segment.NotInLastDays, segment.Number(30)),
	cond(segment.CartAdded, segment.Ever, nil),
	cond(segment.CartAdded, segment.Never, nil),
	cond(segment.Purchased, segment.InLastDays, segment.Number(30)),
	cond(segment.Purchased, segment.NotInLastDays, segment.Number(30)),
	cond(segment.PurchasedAfterLastCart, segment.Yes, nil),
	cond(segment.PurchasedAfterLastCart, segment.No, nil),
	cond(segment.OrderCount, segment.Greater, segment.Number(3)),
	cond(segment.OrderCount, segment.AtLeast, segment.Number(3)),
	cond(segment.OrderCount, segment.Less, segment.Number(3)),
	cond(segment.OrderCount, segment.AtMost, segment.Number(3)),
	cond(segment.OrderCount, segment.Equal, segment.Number(3)),
	cond(segment.TotalSpent, segment.Greater, segment.Number(3)),
	cond(segment.TotalSpent, segment.AtLeast, segment.Number(3)),
	cond(segment.TotalSpent, segment.Less, segment.Number(3)),
	cond(segment.TotalSpent, segment.AtMost, segment.Number(3)),
	cond(segment.TotalSpent, segment.Equal, segment.Number(3)),
	cond(segment.Registered, segment.InLastDays, segment.Number(30)),
	cond(segment.Registered, segment.NotInLastDays, segment.Number(30)),
	cond(segment.Registered, segment.OnOrAfter, newYear),
	cond(segment.Registered, segment.OnOrBefore, newYear),
	cond(segment.CartAdded, segment.InDates, sinceNewYear),
	cond(segment.CartAdded, segment.NotInDates, sinceNewYear),
	cond(segment.Purchased, segment.InDates, sinceNewYear),
	cond(segment.Purchased, segment.NotInDates, sinceNewYear),
	cond(segment.LargestOrder, segment.Greater, segment.Number(3)),
	cond(segment.LargestOrder, segment.AtLeast, segment.Number(3)),
	cond(segment.LargestOrder, segment.Less, segment.Number(3)),
	cond(segment.LargestOrder, segment.AtMost, segment.Number(3)),
	cond(segment.LargestOrder, segment.Equal, segment.Number(3)),
	cond(segment.CartCount, segment.Greater, segment.Number(3)),
	cond(segment.CartCount, segment.AtLeast, segment.Number(3)),
	cond(segment.CartCount, segment.Less, segment.Number(3)),
	cond(segment.CartCount, segment.AtMost, segment.Number(3)),
	cond(segment.CartCount, segment.Equal, segment.Number(3)),
}

// Test 49: a field takes the operators of its table and no other.
func TestNewAllowsOnlyTheOperatorsOfAField(t *testing.T) {
	for _, field := range everyField {
		for _, op := range everyOperator {
			i := slices.IndexFunc(allowedPairs, func(c segment.Condition) bool {
				return c.Field == field && c.Operator == op
			})
			c, want := cond(field, op, nil), []string{"[0] invalid_operator"}
			if i >= 0 {
				c, want = allowedPairs[i], nil
			}
			if got := violations(t, and(c)); !slices.Equal(got, want) {
				t.Errorf("%s %s: got %q, want %q", field, op, got, want)
			}
		}
	}
}
