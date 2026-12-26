package db_test

import (
	"context"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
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

	want := seed.Generate(refDay)
	got := storedPeople(t, pool)
	if len(got) != len(want) {
		t.Fatalf("stored %d people, want %d", len(got), len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Fatalf("person %d differs:\n stored    %+v\n generated %+v", want[i].ID, got[i], want[i])
		}
	}
	count, err := db.NewStore(pool).CountPeople(context.Background())
	if err != nil || count != 5000 {
		t.Errorf("CountPeople = %d, %v", count, err)
	}
}

// storedPeople reads every person and their events back, oldest events first,
// with times in UTC like the generator's.
func storedPeople(t *testing.T, pool *pgxpool.Pool) []seed.Person {
	t.Helper()
	var people []seed.Person
	index := map[int64]int{}

	var p seed.Person
	forEachRow(t, pool, `SELECT id, first_name, last_name, city, email, phone,
			sms_permission, email_permission, registered_at
		FROM people ORDER BY id`,
		[]any{&p.ID, &p.FirstName, &p.LastName, &p.City, &p.Email, &p.Phone,
			&p.SMSPermission, &p.EmailPermission, &p.RegisteredAt},
		func() {
			p.RegisteredAt = p.RegisteredAt.UTC()
			index[p.ID] = len(people)
			people = append(people, p)
		})

	var id, total int64
	var at time.Time
	forEachRow(t, pool, "SELECT person_id, added_at FROM cart_additions ORDER BY person_id, added_at, id",
		[]any{&id, &at},
		func() {
			person := &people[index[id]]
			person.CartAdditions = append(person.CartAdditions, at.UTC())
		})
	forEachRow(t, pool, "SELECT person_id, ordered_at, total_kurus FROM orders ORDER BY person_id, ordered_at, id",
		[]any{&id, &at, &total},
		func() {
			person := &people[index[id]]
			person.Orders = append(person.Orders, seed.Order{OrderedAt: at.UTC(), TotalKurus: total})
		})
	return people
}

// forEachRow scans each row of sql into dest and then calls visit.
func forEachRow(t *testing.T, pool *pgxpool.Pool, sql string, dest []any, visit func()) {
	t.Helper()
	rows, err := pool.Query(context.Background(), sql)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	if _, err := pgx.ForEachRow(rows, dest, func() error { visit(); return nil }); err != nil {
		t.Fatalf("%s: %v", sql, err)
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
