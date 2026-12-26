package segment_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// message is that of the single violation of a rule with one condition.
func message(t *testing.T, c segment.Condition) string {
	t.Helper()
	_, err := segment.New(and(c))
	var all segment.Violations
	if !errors.As(err, &all) || len(all) != 1 || all[0].Code != segment.CodeInvalidValue {
		t.Fatalf("%s %s %v: %v, want one invalid value", c.Field, c.Operator, c.Value, all)
	}
	return all[0].Message
}

// Test 3: every field with every operator that takes a value.
func TestAValueOutOfRangeNamesTheAcceptedRange(t *testing.T) {
	const (
		days   = "1-3650 gün"
		orders = "0-1.000.000 adet"
		carts  = "0-1.000.000 kez"
		money  = "0-100.000.000 TL"
		years  = "2000-2100"
		cities = "81 il"
	)
	early := calendar.Date{Year: 1999, Month: time.December, Day: 31}
	late := calendar.Date{Year: 2101, Month: time.January, Day: 1}
	check := func(c segment.Condition, ranges ...string) {
		t.Helper()
		got := message(t, c)
		for _, want := range ranges {
			if !strings.Contains(got, want) {
				t.Errorf("%s %s %v: %q does not name %q", c.Field, c.Operator, c.Value, got, want)
			}
		}
	}

	for _, op := range []segment.Operator{segment.In, segment.NotIn} {
		check(cond(segment.City, op, segment.Cities{"Londra"}), cities)
	}
	for _, f := range []segment.Field{segment.CartAdded, segment.Purchased, segment.Registered} {
		for _, op := range []segment.Operator{segment.InLastDays, segment.NotInLastDays} {
			check(cond(f, op, segment.Number(0)), days)
			check(cond(f, op, segment.Number(3651)), days)
		}
	}
	for _, f := range []segment.Field{segment.CartAdded, segment.Purchased} {
		for _, op := range []segment.Operator{segment.InDates, segment.NotInDates} {
			check(cond(f, op, segment.DateRange{From: &early}), years)
			check(cond(f, op, segment.DateRange{To: &late}), years)
		}
	}
	for _, op := range []segment.Operator{segment.OnOrAfter, segment.OnOrBefore} {
		check(cond(segment.Registered, op, early), years)
		check(cond(segment.Registered, op, late), years)
	}
	totals := []struct {
		field segment.Field
		limit segment.Number
		want  string
	}{
		{segment.OrderCount, 1_000_000, orders},
		{segment.CartCount, 1_000_000, carts},
		{segment.TotalSpent, 10_000_000_000, money},
		{segment.LargestOrder, 10_000_000_000, money},
	}
	for _, total := range totals {
		for _, op := range []segment.Operator{segment.Greater, segment.AtLeast, segment.Less, segment.AtMost, segment.Equal} {
			check(cond(total.field, op, segment.Number(-1)), total.want)
			check(cond(total.field, op, total.limit+1), total.want)
			// The period of a total has a range of its own.
			check(period(total.field, op, segment.Number(3), 3651), days)
			dated := cond(total.field, op, segment.Number(3))
			dated.Dates = &segment.DateRange{From: &late}
			check(dated, years)
		}
	}
}
