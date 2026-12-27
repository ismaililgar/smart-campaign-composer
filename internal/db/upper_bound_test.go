package db_test

// "In the last N days" is today in Türkiye and the N calendar days before it. An
// event dated after today is outside it, as it is outside a date range that ends
// today.

import (
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

var (
	lastInstantOfToday     = daysAgo(0, 23, 59, 59).Add(999_999 * time.Microsecond)
	firstInstantOfTomorrow = daysAgo(-1, 0, 0, 0)
)

func someoneWithCart(at ...time.Time) customer { return customer{carts: at} }

func someoneWithOrders(at ...time.Time) customer {
	var c customer
	for _, a := range at {
		c.orders = append(c.orders, order{a, 500})
	}
	return c
}

// eventFields are the conditions whose value is the number of days.
var eventFields = []struct {
	field  segment.Field
	person func(at time.Time) customer
}{
	{segment.CartAdded, func(at time.Time) customer { return someoneWithCart(at) }},
	{segment.Purchased, func(at time.Time) customer { return someoneWithOrders(at) }},
	{segment.Registered, func(at time.Time) customer { return customer{registered: at} }},
}

// totals are the conditions with a period, the value one event of 500 cents
// gives them and how to make a person with events.
var totals = []struct {
	field  segment.Field
	one    segment.Number
	person func(at ...time.Time) customer
}{
	{segment.OrderCount, 1, someoneWithOrders},
	{segment.TotalSpent, 500, someoneWithOrders},
	{segment.LargestOrder, 500, someoneWithOrders},
	{segment.CartCount, 1, someoneWithCart},
}

func (f fixture) selected(t *testing.T, c segment.Condition) int {
	t.Helper()
	return f.count(t, allOf(t, c)).Selected.Total
}

// Test 39: both ends of the period, for every use of it.
func TestTheLastDaysEndWithToday(t *testing.T) {
	f := newFixture(t)
	for _, days := range []int{1, 30, 400} {
		firstInstant := daysAgo(days, 0, 0, 0)
		for _, c := range []struct {
			name string
			at   time.Time
			in   int // 1 if it is within the last days
		}{
			{"the microsecond before the first day", firstInstant.Add(-time.Microsecond), 0},
			{"the first instant of the first day", firstInstant, 1},
			{"later today than now", daysAgo(0, 18, 0, 0), 1},
			{"the last microsecond of today", lastInstantOfToday, 1},
			{"the first instant of tomorrow", firstInstantOfTomorrow, 0},
			{"next month", daysAgo(-30, 12, 0, 0), 0},
		} {
			for _, field := range eventFields {
				f.only(t, field.person(c.at))
				for op, want := range map[segment.Operator]int{segment.InLastDays: c.in, segment.NotInLastDays: 1 - c.in} {
					if got := f.selected(t, cond(field.field, op, segment.Number(days))); got != want {
						t.Errorf("%s %s %d, %s: %d, want %d", field.field, op, days, c.name, got, want)
					}
				}
			}
			for _, total := range totals {
				f.only(t, total.person(c.at))
				value := total.one * segment.Number(c.in)
				if got := f.selected(t, inLast(days, total.field, segment.Equal, int(value))); got != 1 {
					t.Errorf("%s %d days, %s: not %d in the period", total.field, days, c.name, value)
				}
			}
		}
	}
}

// Test 39: a future event beside one that counts.
func TestAFutureEventAddsNothingToThePeriod(t *testing.T) {
	f := newFixture(t)
	for _, total := range totals {
		f.only(t, total.person(daysAgo(3, 12, 0, 0), firstInstantOfTomorrow))
		if got := f.selected(t, inLast(30, total.field, segment.Equal, int(total.one))); got != 1 {
			t.Errorf("%s: a future event counts in the period", total.field)
		}
	}
}

// Test 39: a date range that ends today names the same days.
func TestADateRangeEndingTodayIsTheLastDays(t *testing.T) {
	const days = 30
	today := calendar.Date{Year: 2026, Month: time.March, Day: 15}
	first := today.AddDays(-days)
	period := segment.DateRange{From: &first, To: &today}
	// One person for each place an event can be.
	times := []time.Time{daysAgo(days, 0, 0, -1), daysAgo(days, 0, 0, 0), daysAgo(3, 12, 0, 0),
		lastInstantOfToday, firstInstantOfTomorrow}
	var people []customer
	for _, at := range times {
		people = append(people, customer{registered: at, carts: []time.Time{at}, orders: []order{{at, 500}}})
	}
	f := newFixture(t, people...)

	same := func(name string, ranged, last segment.Rule) {
		t.Helper()
		byRange, byDays := f.count(t, ranged), f.count(t, last)
		if byRange != byDays {
			t.Errorf("%s: the range selects %d, the last days %d", name, byRange.Selected.Total, byDays.Selected.Total)
		}
	}
	n := segment.Number(days)
	for _, field := range []segment.Field{segment.CartAdded, segment.Purchased} {
		same(string(field),
			allOf(t, cond(field, segment.InDates, period)), allOf(t, cond(field, segment.InLastDays, n)))
		same("not "+string(field),
			allOf(t, cond(field, segment.NotInDates, period)), allOf(t, cond(field, segment.NotInLastDays, n)))
	}
	same("registered",
		allOf(t, cond(segment.Registered, segment.OnOrAfter, first), cond(segment.Registered, segment.OnOrBefore, today)),
		allOf(t, cond(segment.Registered, segment.InLastDays, n)))
	for _, total := range totals {
		dated := cond(total.field, segment.Equal, total.one)
		dated.Dates = &period
		same(string(total.field), allOf(t, dated), allOf(t, inLast(days, total.field, segment.Equal, int(total.one))))
	}
}
