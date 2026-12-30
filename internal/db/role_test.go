package db_test

import (
	"context"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db/dbtest"
)

// appRights is every table of the schema with what the app may do with it. A new
// table needs an entry here, also when the app gets no right on it.
var appRights = map[string][]string{
	"attempts":          {"SELECT"},
	"campaign_stops":    {"INSERT", "SELECT"},
	"campaigns":         {"INSERT", "SELECT", "UPDATE"},
	"cart_additions":    {"SELECT"},
	"clarifications":    {"INSERT", "SELECT", "UPDATE"},
	"llm_calls":         {"INSERT"},
	"messages":          {"INSERT", "SELECT"},
	"orders":            {"SELECT"},
	"people":            {"SELECT"},
	"provinces":         nil,
	"schema_migrations": nil,
	"send_places":       nil,
	"send_slots":        nil,
	"steady_clock":      {"SELECT", "UPDATE"},
}

// asApp returns a pool on the database of pool whose statements run with the
// rights of the app. It needs no password, but the session user stays the owner.
func asApp(t *testing.T, pool *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	config := pool.Config()
	config.ConnConfig.RuntimeParams["role"] = "campaign_app"
	app, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatalf("pool of the app: %v", err)
	}
	t.Cleanup(app.Close)
	return app
}

// checkAppRights compares the rights of campaign_app, read from the catalog,
// with appRights. Without the role there is no row at all.
func checkAppRights(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	var table, right string
	var granted bool
	got := map[string][]string{}
	// The kinds of table right are those an owner has by default.
	forEachRow(t, pool, `
		SELECT c.relname, k.privilege_type,
			has_table_privilege(r.oid, c.oid, k.privilege_type) OR
			CASE WHEN k.privilege_type IN ('SELECT', 'INSERT', 'UPDATE', 'REFERENCES')
				THEN has_any_column_privilege(r.oid, c.oid, k.privilege_type) ELSE false END
		FROM pg_roles r, pg_class c, aclexplode(acldefault('r', c.relowner)) k
		WHERE r.rolname = 'campaign_app' AND c.relnamespace = 'public'::regnamespace
			AND c.relkind IN ('r', 'p', 'v', 'm', 'f')
		ORDER BY 1, 2`,
		[]any{&table, &right, &granted},
		func() {
			got[table] = slices.Clip(got[table])
			if granted {
				got[table] = append(got[table], right)
			}
		})
	if !reflect.DeepEqual(got, appRights) {
		t.Errorf("rights of campaign_app = %v, want %v", got, appRights)
	}

	temporary := queryInt(t, pool, `SELECT count(*) FROM pg_roles
		WHERE rolname = 'campaign_app' AND NOT has_database_privilege(oid, current_database(), 'TEMPORARY')`)
	if temporary != 1 {
		t.Error("want a role campaign_app that may not create temporary tables")
	}
}

// Test 3.
func TestAppRoleMayOnlyReadThePeopleAndTheirEvents(t *testing.T) {
	pool := dbtest.New(t)
	setup(t, pool)
	checkAppRights(t, pool)
}

// Test 5: a database left by the earlier version, with people.
func TestSetupAddsTheAppRoleWithoutChangingRows(t *testing.T) {
	pool := dbtest.New(t)
	exec(t, pool, "CREATE TABLE schema_migrations (name text PRIMARY KEY)")
	for _, file := range []string{"migrations/001_people.sql", "migrations/002_name_needs_letter.sql"} {
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		exec(t, pool, string(sql))
		exec(t, pool, "INSERT INTO schema_migrations (name) VALUES ('"+file+"')")
	}
	exec(t, pool, `
		INSERT INTO people VALUES (1, 'Ayşe', 'Yılmaz', 'Van', 'a@example.com', '+900000000001', true, false, '2025-01-02 10:00+03');
		INSERT INTO cart_additions (person_id, added_at) VALUES (1, '2026-03-01 10:00+03');
		INSERT INTO orders (person_id, ordered_at, total_kurus) VALUES (1, '2026-03-02 10:00+03', 100)`)
	before := fingerprint(t, pool)

	setup(t, pool)

	checkAppRights(t, pool)
	if fingerprint(t, pool) != before {
		t.Error("rows changed")
	}
}
