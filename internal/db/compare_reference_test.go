package db_test

// The reference of the comparison test: what a rule means, written from the
// ticket in Go, without the package under test or its SQL.

import (
	"slices"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/seed"
	"campaign-composer/internal/segment"
)

var referenceZone = time.FixedZone("reference", 3*60*60)

// referenceStart is the first instant of a day in Türkiye. Days overflow into
// the neighbouring months.
func referenceStart(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, referenceZone)
}

// lastDaysStart starts "the last n days" of 15 March 2026: today and n days back.
func lastDaysStart(n int) time.Time { return referenceStart(2026, time.March, 15-n) }

// endOfToday is the first instant after "the last n days" of that day.
var endOfToday = referenceStart(2026, time.March, 16)

// inLastDays reports whether at falls in "the last n days".
func inLastDays(at time.Time, n int) bool {
	return !at.Before(lastDaysStart(n)) && at.Before(endOfToday)
}

func inRange(at time.Time, from, to *calendar.Date) bool {
	if from != nil && at.Before(referenceStart(from.Year, from.Month, from.Day)) {
		return false
	}
	return to == nil || at.Before(referenceStart(to.Year, to.Month, to.Day+1))
}

func meant(node segment.Node, p seed.Person) bool {
	if g, ok := node.(segment.Group); ok {
		holds := func(child segment.Node) bool { return meant(child, p) }
		if g.Connective == segment.Or {
			return slices.ContainsFunc(g.Children, holds)
		}
		return !slices.ContainsFunc(g.Children, func(child segment.Node) bool { return !holds(child) })
	}
	c := node.(segment.Condition)
	var orderTimes []time.Time
	for _, o := range p.Orders {
		orderTimes = append(orderTimes, o.OrderedAt)
	}
	switch c.Field {
	case segment.City:
		return slices.Contains(c.Value.(segment.Cities), p.City) == (c.Operator == segment.In)
	case segment.CartAdded:
		return happened(c, p.CartAdditions)
	case segment.Purchased:
		return happened(c, orderTimes)
	case segment.Registered:
		switch c.Operator {
		case segment.OnOrAfter:
			day := c.Value.(calendar.Date)
			return inRange(p.RegisteredAt, &day, nil)
		case segment.OnOrBefore:
			day := c.Value.(calendar.Date)
			return inRange(p.RegisteredAt, nil, &day)
		}
		return happened(c, []time.Time{p.RegisteredAt})
	case segment.PurchasedAfterLastCart:
		if len(p.CartAdditions) == 0 {
			return false
		}
		last := slices.MaxFunc(p.CartAdditions, time.Time.Compare)
		after := slices.ContainsFunc(orderTimes, func(at time.Time) bool { return at.After(last) })
		return after == (c.Operator == segment.Yes)
	}
	return compares(c, total(c, p))
}

// happened judges the conditions about whether something happened.
func happened(c segment.Condition, times []time.Time) bool {
	switch c.Operator {
	case segment.Ever:
		return len(times) > 0
	case segment.Never:
		return len(times) == 0
	case segment.InLastDays, segment.NotInLastDays:
		n := int(c.Value.(segment.Number))
		found := slices.ContainsFunc(times, func(at time.Time) bool { return inLastDays(at, n) })
		return found == (c.Operator == segment.InLastDays)
	}
	r := c.Value.(segment.DateRange)
	found := slices.ContainsFunc(times, func(at time.Time) bool { return inRange(at, r.From, r.To) })
	return found == (c.Operator == segment.InDates)
}

// total is the number a comparison looks at, within the period of c.
func total(c segment.Condition, p seed.Person) int64 {
	counts := func(at time.Time) bool {
		switch {
		case c.LastDays != nil:
			return inLastDays(at, *c.LastDays)
		case c.Dates != nil:
			return inRange(at, c.Dates.From, c.Dates.To)
		}
		return true
	}
	var n, sum, largest int64
	if c.Field == segment.CartCount {
		for _, at := range p.CartAdditions {
			if counts(at) {
				n++
			}
		}
		return n
	}
	for _, o := range p.Orders {
		if counts(o.OrderedAt) {
			n, sum, largest = n+1, sum+o.TotalKurus, max(largest, o.TotalKurus)
		}
	}
	switch c.Field {
	case segment.TotalSpent:
		return sum
	case segment.LargestOrder:
		return largest
	}
	return n
}

func compares(c segment.Condition, have int64) bool {
	want := int64(c.Value.(segment.Number))
	switch c.Operator {
	case segment.Greater:
		return have > want
	case segment.AtLeast:
		return have >= want
	case segment.Less:
		return have < want
	case segment.AtMost:
		return have <= want
	}
	return have == want
}
