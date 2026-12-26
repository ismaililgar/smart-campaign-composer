package db_test

import (
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// The fixture's now is 15 March 2026, so these tests look at last November.
func november(day, hour, minute, second int) time.Time {
	return time.Date(2025, time.November, day, hour, minute, second, 0, turkey)
}

func novemberDay(day int) *calendar.Date {
	return &calendar.Date{Year: 2025, Month: time.November, Day: day}
}

// Test 55: both ends of a date range are included.
func TestCountInDates(t *testing.T) {
	whole := segment.DateRange{From: novemberDay(1), To: novemberDay(30)}
	oneDay := segment.DateRange{From: novemberDay(1), To: novemberDay(1)}
	since := segment.DateRange{From: novemberDay(1)}
	until := segment.DateRange{To: novemberDay(30)}
	before, first, last, after := november(1, 0, 0, -1), november(1, 0, 0, 0), november(30, 23, 59, 59), november(31, 0, 0, 0)

	f := newFixture(t)
	for _, field := range []struct {
		field  segment.Field
		person func(at time.Time) customer
	}{
		{segment.CartAdded, func(at time.Time) customer { return customer{carts: []time.Time{at}} }},
		{segment.Purchased, func(at time.Time) customer { return customer{orders: []order{{at, 100}}} }},
	} {
		check := func(name string, person customer, r segment.DateRange, in int) {
			t.Helper()
			f.only(t, person)
			for op, want := range map[segment.Operator]int{segment.InDates: in, segment.NotInDates: 1 - in} {
				if got := f.count(t, allOf(t, cond(field.field, op, r))).Selected.Total; got != want {
					t.Errorf("%s %s, %s: %d, want %d", field.field, op, name, got, want)
				}
			}
		}
		check("a second before", field.person(before), whole, 0)
		check("first instant", field.person(first), whole, 1)
		check("last second", field.person(last), whole, 1)
		check("the next day", field.person(after), whole, 0)
		check("one day: before", field.person(before), oneDay, 0)
		check("one day: start", field.person(first), oneDay, 1)
		check("one day: end", field.person(november(1, 23, 59, 59)), oneDay, 1)
		check("one day: after", field.person(november(2, 0, 0, 0)), oneDay, 0)
		check("since: before", field.person(before), since, 0)
		check("since: later", field.person(after), since, 1)
		check("until: earlier", field.person(before), until, 1)
		check("until: last second", field.person(last), until, 1)
		check("until: after", field.person(after), until, 0)
		check("never happened", customer{}, whole, 0)
	}
}
