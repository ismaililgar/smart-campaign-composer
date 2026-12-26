package db_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/person"
	"campaign-composer/internal/person/persontest"
)

const insertPerson = `INSERT INTO people
	(id, first_name, last_name, city, email, phone, sms_permission, email_permission, registered_at)
	VALUES ($1, $2, $3, $4, 'x' || $1::bigint, 'y' || $1::bigint, true, true, now())`

// violated returns the name of the constraint an insert broke, or "".
func violated(t *testing.T, pool *pgxpool.Pool, id int, first, last, city string) string {
	t.Helper()
	_, err := pool.Exec(context.Background(), insertPerson, id, first, last, city)
	if err == nil {
		return ""
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName == "" {
		t.Fatalf("insert %q %q %q: %v", first, last, city, err)
	}
	return pgErr.ConstraintName
}

func TestDatabaseEnforcesNameRule(t *testing.T) {
	pool := dbtest.New(t)
	setup(t, pool)

	for i, c := range persontest.NameCases {
		first, last := "", ""
		if !c.Valid {
			first, last = "people_first_name_valid", "people_last_name_valid"
		}
		if got := violated(t, pool, 10_000+2*i, c.Name, "Veli", "Van"); got != first {
			t.Errorf("%s as first name %q: violated %q, want %q", c.Label, c.Name, got, first)
		}
		if got := violated(t, pool, 10_001+2*i, "Ali", c.Name, "Van"); got != last {
			t.Errorf("%s as last name %q: violated %q, want %q", c.Label, c.Name, got, last)
		}
	}
}

// The Go check and the database constraint must agree on every character, also
// when the database uses the C locale. Each character is tried alone and next to
// a letter: alone, anything that is not a letter is rejected for lack of one.
func TestGoAndDatabaseAgreeOnEveryCharacter(t *testing.T) {
	pool := dbtest.New(t)
	setup(t, pool)
	cLocale := newCLocaleDatabase(t, pool)
	setup(t, cLocale)

	for _, prefix := range []string{"", "A"} {
		var want []int32
		for r := rune(1); r <= utf8.MaxRune; r++ {
			if utf8.ValidRune(r) && person.ValidName(prefix+string(r)) {
				want = append(want, r)
			}
		}
		for _, p := range []*pgxpool.Pool{pool, cLocale} {
			// Every code point except NUL (not storable) and the surrogates.
			rows, err := p.Query(context.Background(), `
				SELECT code FROM generate_series(1, 1114111) AS code
				WHERE code NOT BETWEEN 55296 AND 57343 AND is_valid_name($1 || chr(code))
				ORDER BY code`, prefix)
			if err != nil {
				t.Fatal(err)
			}
			accepted, err := pgx.CollectRows(rows, pgx.RowTo[int32])
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(accepted, want) {
				t.Errorf("after %q the database accepts %d characters, Go %d", prefix, len(accepted), len(want))
			}
		}
	}
}

// newCLocaleDatabase creates a second database next to the one of pool.
func newCLocaleDatabase(t *testing.T, pool *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	config := pool.Config()
	name := config.ConnConfig.Database + "_c"
	exec(t, pool, "CREATE DATABASE "+name+" LOCALE 'C' ENCODING 'UTF8' TEMPLATE template0")
	config.ConnConfig.Database = name
	second, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		second.Close()
		exec(t, pool, "DROP DATABASE "+name+" WITH (FORCE)")
	})
	return second
}

func TestDatabaseEnforcesCityList(t *testing.T) {
	pool := dbtest.New(t)
	setup(t, pool)

	rows, err := pool.Query(context.Background(), "SELECT name FROM provinces")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Sorted(slices.Values(person.Provinces))
	slices.Sort(stored)
	if !slices.Equal(stored, want) {
		t.Fatalf("database provinces differ from person.Provinces:\n%s\n%s",
			strings.Join(stored, ", "), strings.Join(want, ", "))
	}

	for i, city := range []string{"", "Istanbul", "istanbul", "Londra", "İstanbul "} {
		if got := violated(t, pool, 20_000+i, "Ali", "Veli", city); got != "people_city_fkey" {
			t.Errorf("city %q: violated %q", city, got)
		}
	}
}
