package db_test

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/seed"
	"campaign-composer/internal/segment"
)

// allPairs is every allowed field and operator.
var allPairs = func() (pairs []segment.Condition) {
	for field, operators := range map[segment.Field]string{
		segment.City:                   "in not_in",
		segment.CartAdded:              "in_last_days not_in_last_days ever never in_dates not_in_dates",
		segment.Purchased:              "in_last_days not_in_last_days in_dates not_in_dates",
		segment.PurchasedAfterLastCart: "yes no",
		segment.OrderCount:             "gt gte lt lte eq",
		segment.TotalSpent:             "gt gte lt lte eq",
		segment.LargestOrder:           "gt gte lt lte eq",
		segment.CartCount:              "gt gte lt lte eq",
		segment.Registered:             "on_or_after on_or_before in_last_days not_in_last_days",
	} {
		for _, op := range strings.Fields(operators) {
			pairs = append(pairs, segment.Condition{Field: field, Operator: segment.Operator(op)})
		}
	}
	// Map order is random; the rules must not be.
	slices.SortFunc(pairs, func(a, b segment.Condition) int {
		return cmp.Compare(string(a.Field)+" "+string(a.Operator), string(b.Field)+" "+string(b.Operator))
	})
	return pairs
}()

// generator makes rules from a fixed seed. Values are often taken from a person,
// so that the boundaries are hit.
type generator struct {
	rng    *rand.Rand
	people []seed.Person
	seen   map[string]bool
	left   int // conditions the rule may still take
}

// moment is a day something happened to somebody, or any day of the last 400.
func (g *generator) moment() time.Time {
	p := g.people[g.rng.IntN(len(g.people))]
	switch {
	case len(p.Orders) > 0 && g.rng.IntN(3) == 0:
		return p.Orders[g.rng.IntN(len(p.Orders))].OrderedAt
	case len(p.CartAdditions) > 0 && g.rng.IntN(2) == 0:
		return p.CartAdditions[g.rng.IntN(len(p.CartAdditions))]
	}
	return referenceStart(2026, time.March, 15-g.rng.IntN(400))
}

func (g *generator) date() calendar.Date {
	year, month, day := g.moment().In(referenceZone).Date()
	return calendar.Date{Year: year, Month: month, Day: day}
}

func (g *generator) dates() segment.DateRange {
	from, to := g.date(), g.date()
	if referenceStart(from.Year, from.Month, from.Day).After(referenceStart(to.Year, to.Month, to.Day)) {
		from, to = to, from
	}
	switch g.rng.IntN(4) {
	case 0:
		return segment.DateRange{From: &from}
	case 1:
		return segment.DateRange{To: &to}
	}
	return segment.DateRange{From: &from, To: &to}
}

// days reaches back to some moment, or a little less.
func (g *generator) days() int {
	back := int(referenceStart(2026, time.March, 15).Sub(g.moment()).Hours() / 24)
	return min(max(back+g.rng.IntN(3), 1), 3650)
}

// amount is what somebody ordered, at once or in all, or any sum near those.
func (g *generator) amount() segment.Number {
	var sum, one int64
	if p := g.people[g.rng.IntN(len(g.people))]; len(p.Orders) > 0 {
		one = p.Orders[g.rng.IntN(len(p.Orders))].TotalKurus
		for _, o := range p.Orders {
			sum += o.TotalKurus
		}
	}
	return segment.Number([]int64{0, one, sum, g.rng.Int64N(1_000_000)}[g.rng.IntN(4)])
}
