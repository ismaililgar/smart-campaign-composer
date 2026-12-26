package db_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/seed"
)

var refDay = seed.Date{Year: 2026, Month: time.March, Day: 15}

func setup(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if err := db.Setup(context.Background(), pool, refDay); err != nil {
		t.Fatalf("setup: %v", err)
	}
}

func queryInt(t *testing.T, pool *pgxpool.Pool, sql string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func TestSetupInstallsTheGeneratedPeople(t *testing.T) {
	pool := dbtest.New(t)
	setup(t, pool)

	carts, orders, spent := 0, 0, int64(0)
	for _, p := range seed.Generate(refDay) {
		carts += len(p.CartAdditions)
		orders += len(p.Orders)
		for _, o := range p.Orders {
			spent += o.TotalKurus
		}
	}
	for sql, want := range map[string]int{
		"SELECT count(*) FROM people":         5000,
		"SELECT count(*) FROM cart_additions": carts,
		"SELECT count(*) FROM orders":         orders,
		"SELECT sum(total_kurus) FROM orders": int(spent),
	} {
		if got := queryInt(t, pool, sql); got != want {
			t.Errorf("%s = %d, want %d", sql, got, want)
		}
	}
	count, err := db.NewStore(pool).CountPeople(context.Background())
	if err != nil || count != 5000 {
		t.Errorf("CountPeople = %d, %v", count, err)
	}
}

func TestSetupAgainChangesNothing(t *testing.T) {
	pool := dbtest.New(t)
	setup(t, pool)
	before := fingerprint(t, pool)

	// A restart on a later day.
	err := db.Setup(context.Background(), pool, seed.Date{Year: 2026, Month: time.April, Day: 1})
	if err != nil {
		t.Fatalf("second setup: %v", err)
	}
	if after := fingerprint(t, pool); after != before {
		t.Fatal("data changed on the second setup")
	}
}

func TestConcurrentSetupsSeedOnce(t *testing.T) {
	pool := dbtest.New(t)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := db.Setup(context.Background(), pool, refDay); err != nil {
				t.Errorf("setup: %v", err)
			}
		})
	}
	wg.Wait()
	if got := queryInt(t, pool, "SELECT count(*) FROM people"); got != 5000 {
		t.Fatalf("got %d people, want 5000", got)
	}
}

func TestFailedMigrationLeavesNothingBehind(t *testing.T) {
	pool := dbtest.New(t)
	exec(t, pool, "CREATE TABLE orders (unrelated int)") // makes the migration fail midway

	if err := db.Setup(context.Background(), pool, refDay); err == nil {
		t.Fatal("setup succeeded")
	}
	left := queryInt(t, pool, "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'")
	if left != 1 {
		t.Fatalf("%d tables left, want only the one made by the test", left)
	}
}

func TestFailedSeedLeavesNoPartialData(t *testing.T) {
	pool := dbtest.New(t)
	setup(t, pool)
	exec(t, pool, "TRUNCATE people CASCADE")
	// Orders are written last, so people are already inserted when this fails.
	exec(t, pool, `
		CREATE FUNCTION fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE 'interrupted'; END $$;
		CREATE TRIGGER fail BEFORE INSERT ON orders EXECUTE FUNCTION fail()`)

	if err := db.Setup(context.Background(), pool, refDay); err == nil {
		t.Fatal("setup succeeded")
	}
	if got := queryInt(t, pool, "SELECT count(*) FROM people"); got != 0 {
		t.Fatalf("%d people left behind", got)
	}

	exec(t, pool, "DROP TRIGGER fail ON orders")
	setup(t, pool)
	if got := queryInt(t, pool, "SELECT count(*) FROM people"); got != 5000 {
		t.Fatalf("got %d people after retrying, want 5000", got)
	}
}

// fingerprint summarises every row of the seeded tables.
func fingerprint(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var sum string
	err := pool.QueryRow(context.Background(), `
		SELECT md5(concat(
			(SELECT string_agg(concat_ws('|', id, first_name, last_name, city, email, phone,
				sms_permission, email_permission, extract(epoch FROM registered_at)), ';' ORDER BY id) FROM people),
			(SELECT string_agg(concat_ws('|', id, person_id, extract(epoch FROM added_at)), ';' ORDER BY id) FROM cart_additions),
			(SELECT string_agg(concat_ws('|', id, person_id, extract(epoch FROM ordered_at), total_kurus), ';' ORDER BY id) FROM orders)
		))`).Scan(&sum)
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	return sum
}

func TestTwoInstallationsOfTheSameDayAreIdentical(t *testing.T) {
	first, second := dbtest.New(t), dbtest.New(t)
	setup(t, first)
	var name string
	if err := second.QueryRow(context.Background(), "SELECT current_database()").Scan(&name); err != nil {
		t.Fatal(err)
	}
	exec(t, second, "ALTER DATABASE "+name+" SET timezone = 'Pacific/Kiritimati'")
	second.Reset()
	setup(t, second)

	if fingerprint(t, first) != fingerprint(t, second) {
		t.Fatal("two installations differ")
	}
}
