package db_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/segment"
)

func migrateOnly(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if err := db.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
}

// Test 9.
func TestMigrateAddsTheSchemaAndNoPeople(t *testing.T) {
	pool := dbtest.New(t)
	migrateOnly(t, pool)
	migrateOnly(t, pool)

	if got := queryInt(t, pool, "SELECT count(*) FROM people"); got != 0 {
		t.Errorf("%d people, want none", got)
	}
}

// Test 10.
func TestCountsWithoutPeopleAreZero(t *testing.T) {
	pool := dbtest.New(t)
	migrateOnly(t, pool)
	f := fixture{pool: pool, store: db.NewStore(asApp(t, pool))}

	if got, err := f.store.CountPeople(context.Background()); got != 0 || err != nil {
		t.Errorf("CountPeople = %d, %v; want 0", got, err)
	}
	for name, c := range map[string]struct {
		rule     segment.Rule
		everyone bool
	}{
		"conditions": {allOf(t, cond(segment.City, segment.In, segment.Cities{"İzmir"}),
			cond(segment.OrderCount, segment.AtLeast, segment.Number(1))), false},
		"everyone": {segment.Everyone(), true},
	} {
		want := db.RecipientCounts{Everyone: c.everyone}
		if got := f.count(t, c.rule); got != want {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
}

// Test 11.
func TestSetupAndMigrateInEitherOrder(t *testing.T) {
	migratedFirst := dbtest.New(t)
	migrateOnly(t, migratedFirst)
	setup(t, migratedFirst)
	if got := queryInt(t, migratedFirst, "SELECT count(*) FROM people"); got != 5000 {
		t.Errorf("migrate, then setup: %d people, want 5000", got)
	}

	before := fingerprint(t, migratedFirst)
	migrateOnly(t, migratedFirst)
	if fingerprint(t, migratedFirst) != before {
		t.Error("setup, then migrate: the people changed")
	}
}
