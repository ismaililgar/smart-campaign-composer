package db_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"campaign-composer/internal/db/dbtest"
)

const aKey = "7d9a3f2e-1b4c-4a8d-9e6f-0c5b2a1d8e47"

// code is the SQLSTATE of err, or "" for none.
func code(err error) string {
	var e *pgconn.PgError
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// Row 46: the database keeps one campaign for a key, and the app cannot move it.
func TestAKeyIsStoredOnceAndNeverChanged(t *testing.T) {
	pool := dbtest.New(t)
	migrateOnly(t, pool)
	app := asApp(t, pool)
	ctx := context.Background()
	run := func(sql string, args ...any) string {
		_, err := app.Exec(ctx, sql, args...)
		if err != nil && code(err) == "" {
			t.Fatal(err)
		}
		return code(err)
	}

	const insert = "INSERT INTO campaigns (brief, request_key) VALUES ($1, $2)"
	for range 2 { // any number of campaigns without a key
		if got := run(insert, "no key", nil); got != "" {
			t.Errorf("no key: %q", got)
		}
	}
	if got := run(insert, "first", aKey); got != "" {
		t.Fatalf("a key: %q", got)
	}
	if got := run(insert, "second", aKey); got != "23505" {
		t.Errorf("the same key again: %q, want a unique violation", got)
	}
	for _, sql := range []string{
		"UPDATE campaigns SET request_key = NULL",
		"UPDATE campaigns SET request_key = gen_random_uuid() WHERE brief = 'no key'",
	} {
		if got := run(sql); got != "42501" {
			t.Errorf("%s: %q, want refused for the app", sql, got)
		}
	}
	if got := queryInt(t, pool, "SELECT count(*) FROM campaigns WHERE request_key = '"+aKey+"' AND brief = 'first'"); got != 1 {
		t.Errorf("%d campaigns keep the key, want the first", got)
	}
}

// Row 46: a database that already has campaigns.
func TestTheKeyIsAddedToADatabaseWithCampaigns(t *testing.T) {
	pool := dbtest.New(t)
	exec(t, pool, "CREATE TABLE schema_migrations (name text PRIMARY KEY)")
	for _, file := range []string{"migrations/001_people.sql", "migrations/002_name_needs_letter.sql",
		"migrations/003_app_role.sql", "migrations/004_campaigns.sql"} {
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		exec(t, pool, string(sql))
		exec(t, pool, "INSERT INTO schema_migrations (name) VALUES ('"+file+"')")
	}
	exec(t, pool, `INSERT INTO campaigns (brief, state, rule, message) VALUES
		('a', 'ready', '{"version":1,"everyone":true}', ''), ('a', 'question', NULL, 'Hangisi?'), ('b', 'preparing', NULL, '')`)
	const columns = "SELECT string_agg(concat_ws('|', id, brief, state, rule, message, attempt, attempt_ends_at, created_at), ';' ORDER BY id) FROM campaigns"
	read := func() (all string) {
		if err := pool.QueryRow(context.Background(), columns).Scan(&all); err != nil {
			t.Fatal(err)
		}
		return all
	}
	before := read()

	migrateOnly(t, pool)

	if after := read(); after != before {
		t.Errorf("the campaigns changed: %s, was %s", after, before)
	}
	if got := queryInt(t, pool, "SELECT count(*) FROM campaigns WHERE request_key IS NULL"); got != 3 {
		t.Errorf("%d campaigns without a key, want 3", got)
	}
}
