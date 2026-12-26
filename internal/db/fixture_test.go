package db_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/segment"
)

var turkey = time.FixedZone("TRT", 3*60*60)

// now is noon of 15 March 2026 in Türkiye, the instant the counts are made at.
var now = time.Date(2026, time.March, 15, 12, 0, 0, 0, turkey)

// daysAgo is an instant that many calendar days before today, in Türkiye.
func daysAgo(days, hour, minute, second int) time.Time {
	return time.Date(2026, time.March, 15-days, hour, minute, second, 0, turkey)
}

// customer is a Person made for a test. The zero value lives in İzmir, permits
// both channels, registered long ago and has never shopped.
type customer struct {
	city           string
	noSMS, noEmail bool
	registered     time.Time
	carts          []time.Time
	orders         []order
}

type order struct {
	at    time.Time
	kurus int64
}

type fixture struct {
	pool  *pgxpool.Pool
	store *db.Store
}

// newFixture returns a database with the schema and the given people only.
func newFixture(t *testing.T, people ...customer) fixture {
	t.Helper()
	pool := dbtest.New(t)
	setup(t, pool)
	f := fixture{pool: pool, store: db.NewStore(asApp(t, pool))}
	f.only(t, people...)
	return f
}

// only replaces everyone in the database with people.
func (f fixture) only(t *testing.T, people ...customer) {
	t.Helper()
	exec(t, f.pool, "TRUNCATE people CASCADE")
	insert := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.pool.Exec(context.Background(), sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for i, c := range people {
		id := i + 1
		if c.city == "" {
			c.city = "İzmir"
		}
		if c.registered.IsZero() {
			c.registered = daysAgo(500, 12, 0, 0)
		}
		insert(`INSERT INTO people VALUES ($1, 'Ayşe', 'Yılmaz', $2, $3, $4, $5, $6, $7)`,
			id, c.city, fmt.Sprintf("k%d@example.com", id), fmt.Sprintf("+900000000%03d", id),
			!c.noSMS, !c.noEmail, c.registered)
		for _, at := range c.carts {
			insert("INSERT INTO cart_additions (person_id, added_at) VALUES ($1, $2)", id, at)
		}
		for _, o := range c.orders {
			insert("INSERT INTO orders (person_id, ordered_at, total_kurus) VALUES ($1, $2, $3)", id, o.at, o.kurus)
		}
	}
}

func (f fixture) count(t *testing.T, rule segment.Rule) db.RecipientCounts {
	t.Helper()
	got, err := f.store.CountRecipients(context.Background(), rule, now)
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	return got
}

// allOf returns the rule that requires every one of nodes.
func allOf(t *testing.T, nodes ...segment.Node) segment.Rule {
	t.Helper()
	rule, err := segment.New(segment.Group{Connective: segment.And, Children: nodes})
	if err != nil {
		t.Fatalf("rule: %v", err)
	}
	return rule
}

func cond(f segment.Field, op segment.Operator, v segment.Value) segment.Condition {
	return segment.Condition{Field: f, Operator: op, Value: v}
}
