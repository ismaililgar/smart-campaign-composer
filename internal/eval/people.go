// Package eval measures how well a language model turns briefs into segments and
// texts: 25 briefs with what is right for each, a small set of people with
// boundary cases, and a report.
package eval

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// Today is the day every brief is written on, so that runs can be compared.
var Today = calendar.Date{Year: 2026, Month: time.December, Day: 29}

type order struct {
	at    time.Time
	kurus int64
}

// somebody is one of the people the rules are measured with. The name says what
// is special; two names that differ in little stand on two sides of a boundary.
type somebody struct {
	name, city string
	registered time.Time // zero: long ago
	carts      []time.Time
	orders     []order
}

// first and last are the first and the last second of the day n days ago.
func first(n int) time.Time { return Today.AddDays(-n).Start() }
func last(n int) time.Time  { return Today.AddDays(1 - n).Start().Add(-time.Second) }

func on(month time.Month, day int) time.Time {
	return calendar.Date{Year: 2026, Month: month, Day: day}.Start().Add(12 * time.Hour)
}

func carts(at ...time.Time) []time.Time { return at }

// spent is orders of the same sum, in cents.
func spent(kurus int64, at ...time.Time) (orders []order) {
	for _, t := range at {
		orders = append(orders, order{t, kurus})
	}
	return orders
}

var people = []somebody{
	{name: "istanbul cart 10d", city: "İstanbul", carts: carts(first(10))},
	{name: "istanbul cart 30d order 45d", city: "İstanbul", carts: carts(first(30)), orders: spent(100_00, first(45))},
	{name: "istanbul cart 31d", city: "İstanbul", carts: carts(last(31))},
	{name: "istanbul cart 10d order 5d", city: "İstanbul", carts: carts(first(10)), orders: spent(100_00, first(5))},
	{name: "istanbul order 20d cart 10d", city: "İstanbul", carts: carts(first(10)), orders: spent(100_00, first(20))},
	{name: "istanbul nothing", city: "İstanbul"},
	{name: "istanbul 3 orders in 90d", city: "İstanbul", orders: spent(100_00, first(80), first(85), first(90))},
	{name: "istanbul 2 orders in 90d, 1 at 91d", city: "İstanbul", orders: spent(100_00, first(80), first(85), last(91))},
	{name: "ankara cart 10d", city: "Ankara", carts: carts(first(10))},
	{name: "ankara 5000", city: "Ankara", orders: append(spent(2_000_00, first(100)), spent(3_000_00, first(200))...)},
	{name: "ankara 4999.99", city: "Ankara", orders: spent(4_999_99, first(100))},
	{name: "ankara registered 1 January 2026, order 61d", city: "Ankara",
		registered: calendar.Date{Year: 2026, Month: time.January, Day: 1}.Start(), orders: spent(100_00, last(61))},
	{name: "ankara registered 31 December 2025, order 60d", city: "Ankara",
		registered: calendar.Date{Year: 2026, Month: time.January, Day: 1}.Start().Add(-time.Second), orders: spent(100_00, first(60))},
	{name: "izmir cart 10d", city: "İzmir", carts: carts(first(10))},
	{name: "izmir 5000.01 at 10d", city: "İzmir", orders: spent(5_000_01, first(10))},
	{name: "izmir 3000.01 at 150d", city: "İzmir", orders: spent(3_000_01, first(150))},
	{name: "bursa 4 orders of 3000", city: "Bursa", orders: spent(3_000_00, first(10), first(20), first(30), first(40))},
	{name: "van registered 10d", city: "Van", registered: first(10)},
	{name: "antalya order 26 November", city: "Antalya", orders: spent(100_00, on(time.November, 26))},
	{name: "antalya order 27 November", city: "Antalya", orders: spent(100_00, on(time.November, 27))},
	{name: "antalya order 29 November", city: "Antalya", orders: spent(100_00, first(30))},
	{name: "kocaeli 3000 at 200d", city: "Kocaeli", orders: spent(3_000_00, first(200))},
	{name: "eskisehir 5 carts", city: "Eskişehir", carts: carts(first(1), first(2), first(3), first(4), first(5))},
	{name: "trabzon order 400d", city: "Trabzon", orders: spent(100_00, first(400))},
}

// all but these people.
func allBut(names ...string) (rest []string) {
	for _, p := range people {
		if !slices.Contains(names, p.name) {
			rest = append(rest, p.name)
		}
	}
	return rest
}

// Selector finds the people of a rule in a database.
type Selector struct {
	store  *db.Store
	people []somebody
}

// NewSelector puts the people into the database, which must have the schema and
// nobody in it: these are no people of a real database.
func NewSelector(ctx context.Context, pool *pgxpool.Pool) (*Selector, error) {
	return newSelector(ctx, pool, people)
}

// NewUnseenSelector does the same with the people for the Unseen briefs.
func NewUnseenSelector(ctx context.Context, pool *pgxpool.Pool) (*Selector, error) {
	return newSelector(ctx, pool, unseenPeople)
}

func newSelector(ctx context.Context, pool *pgxpool.Pool, people []somebody) (*Selector, error) {
	store := db.NewStore(pool)
	if n, err := store.CountPeople(ctx); err != nil {
		return nil, err
	} else if n != 0 {
		return nil, errors.New("the database of the eval must have no people")
	}
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for i, p := range people {
			id := int64(i + 1)
			if p.registered.IsZero() {
				p.registered = first(900)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO people VALUES ($1, 'Ayşe', 'Yılmaz', $2, $3, $4, true, true, $5)`,
				id, p.city, fmt.Sprintf("k%d@example.com", id), fmt.Sprintf("+900000000%03d", id), p.registered); err != nil {
				return err
			}
			for _, at := range p.carts {
				if _, err := tx.Exec(ctx, "INSERT INTO cart_additions (person_id, added_at) VALUES ($1, $2)", id, at); err != nil {
					return err
				}
			}
			for _, o := range p.orders {
				if _, err := tx.Exec(ctx, "INSERT INTO orders (person_id, ordered_at, total_kurus) VALUES ($1, $2, $3)",
					id, o.at, o.kurus); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return &Selector{store, people}, err
}

// Names are the people rule selects, in the order of the list above.
func (s *Selector) Names(ctx context.Context, rule segment.Rule) ([]string, error) {
	ids, err := s.store.Selected(ctx, rule, Today.Start().Add(12*time.Hour))
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = s.people[id-1].name
	}
	return names, err
}
