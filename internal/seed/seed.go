// Package seed generates the fake people the application is installed with.
// It is pure: the reference day is the only input.
package seed

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"campaign-composer/internal/person"
)

// Count is the number of people generated.
const Count = 5000

// Date is a calendar day. Being free of a clock and a time zone, it pins down
// the generated data completely.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// Today returns the calendar day in Türkiye at the given instant.
func Today(now time.Time) Date {
	year, month, d := now.In(turkey).Date()
	return Date{Year: year, Month: month, Day: d}
}

// Person is a generated Person with their shopping history.
type Person struct {
	ID              int64
	FirstName       string
	LastName        string
	City            string
	Email           string
	Phone           string
	SMSPermission   bool
	EmailPermission bool
	RegisteredAt    time.Time
	CartAdditions   []time.Time // oldest first
	Orders          []Order     // oldest first
}

// Order is one completed purchase.
type Order struct {
	OrderedAt  time.Time
	TotalKurus int64 // money is kept in kuruş, never in floating point
}

// turkey is a fixed offset (no daylight saving since 2016), so no time zone
// database is involved.
var turkey = time.FixedZone("Europe/Istanbul", 3*60*60)

const day = 24 * time.Hour

// Generate returns the same Count people every time it is given the same day.
func Generate(ref Date) []Person {
	// A fixed source: changing it changes the data of every new installation.
	rng := rand.New(rand.NewPCG(2026, 1))
	// Every event lies before the reference day starts, so none is ever in the
	// future however early in the day the installation happens.
	end := time.Date(ref.Year, ref.Month, ref.Day, 0, 0, 0, 0, turkey).UTC()
	people := make([]Person, Count)
	for i := range people {
		var p Person
		if i < len(scenarios) {
			p = scenarios[i].person(end)
		} else {
			p = randomPerson(rng, end)
		}
		p.ID = int64(i + 1)
		p.Email = fmt.Sprintf("kisi%04d@example.com", p.ID)
		p.Phone = fmt.Sprintf("+90000%07d", p.ID)
		people[i] = p
	}
	return people
}

func randomPerson(rng *rand.Rand, end time.Time) Person {
	// Registered between 1 and 900 days before the reference day.
	registeredAt := randomTime(rng, end.Add(-900*day), end)
	p := Person{
		FirstName:       pick(rng, firstNames),
		LastName:        pick(rng, lastNames),
		City:            randomCity(rng),
		SMSPermission:   rng.IntN(100) < 70,
		EmailPermission: rng.IntN(100) < 60,
		RegisteredAt:    registeredAt,
	}
	// About a third never add to a cart, and about two fifths never order.
	if rng.IntN(100) < 65 {
		p.CartAdditions = randomTimes(rng, 1+rng.IntN(4), registeredAt, end)
	}
	if rng.IntN(100) < 60 {
		for _, at := range randomTimes(rng, 1+rng.IntN(6), registeredAt, end) {
			// 50,00 TL to 5.000,00 TL.
			p.Orders = append(p.Orders, Order{OrderedAt: at, TotalKurus: 5_000 + rng.Int64N(495_001)})
		}
	}
	return p
}

// randomTimes returns n instants in [from, end), oldest first. Half are drawn
// from the last 60 days so that "in the last N days" conditions match people.
func randomTimes(rng *rand.Rand, n int, from, end time.Time) []time.Time {
	recent := end.Add(-60 * day)
	if recent.Before(from) {
		recent = from
	}
	times := make([]time.Time, n)
	for i := range times {
		lower := from
		if rng.IntN(2) == 0 {
			lower = recent
		}
		times[i] = randomTime(rng, lower, end)
	}
	slices.SortFunc(times, time.Time.Compare)
	return times
}

// randomTime returns a whole second in [from, end).
func randomTime(rng *rand.Rand, from, end time.Time) time.Time {
	return from.Add(time.Duration(rng.Int64N(int64(end.Sub(from)/time.Second))) * time.Second)
}

// randomCity favours the largest cities so city segments have an audience.
func randomCity(rng *rand.Rand) string {
	switch n := rng.IntN(100); {
	case n < 25:
		return "İstanbul"
	case n < 35:
		return "Ankara"
	case n < 43:
		return "İzmir"
	}
	return pick(rng, person.Provinces)
}

func pick(rng *rand.Rand, values []string) string {
	return values[rng.IntN(len(values))]
}
