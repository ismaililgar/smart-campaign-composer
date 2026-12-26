package segment_test

import (
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

func and(children ...segment.Node) segment.Group {
	return segment.Group{Connective: segment.And, Children: children}
}

func or(children ...segment.Node) segment.Group {
	return segment.Group{Connective: segment.Or, Children: children}
}

func cond(f segment.Field, op segment.Operator, v segment.Value) segment.Condition {
	return segment.Condition{Field: f, Operator: op, Value: v}
}

func period(f segment.Field, op segment.Operator, v segment.Value, days int) segment.Condition {
	return segment.Condition{Field: f, Operator: op, Value: v, LastDays: &days}
}

// Test 1: every field with every operator it allows.
func TestNewAcceptsEveryFieldAndOperator(t *testing.T) {
	cases := []segment.Condition{
		cond(segment.City, segment.In, segment.Cities{"İstanbul", "Ankara"}),
		cond(segment.City, segment.NotIn, segment.Cities{"İzmir"}),
		cond(segment.CartAdded, segment.InLastDays, segment.Number(30)),
		cond(segment.CartAdded, segment.NotInLastDays, segment.Number(30)),
		cond(segment.Purchased, segment.InLastDays, segment.Number(30)),
		cond(segment.Purchased, segment.NotInLastDays, segment.Number(30)),
		cond(segment.PurchasedAfterLastCart, segment.Yes, nil),
		cond(segment.PurchasedAfterLastCart, segment.No, nil),
		cond(segment.Registered, segment.OnOrAfter, calendar.Date{Year: 2026, Month: time.January, Day: 1}),
		cond(segment.Registered, segment.OnOrBefore, calendar.Date{Year: 2026, Month: time.January, Day: 1}),
		cond(segment.Registered, segment.InLastDays, segment.Number(90)),
		cond(segment.Registered, segment.NotInLastDays, segment.Number(90)),
	}
	for _, f := range []segment.Field{segment.OrderCount, segment.TotalSpent} {
		for _, op := range []segment.Operator{segment.Greater, segment.AtLeast, segment.Less, segment.AtMost, segment.Equal} {
			cases = append(cases, cond(f, op, segment.Number(3)), period(f, op, segment.Number(3), 30))
		}
	}
	for _, c := range cases {
		if _, err := segment.New(and(c)); err != nil {
			t.Errorf("%s %s %v (period %v): %v", c.Field, c.Operator, c.Value, c.LastDays != nil, err)
		}
	}
}
