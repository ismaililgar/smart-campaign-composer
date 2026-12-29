package db_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// workerRights is every table of the schema with what the worker may do with it.
var workerRights = map[string][]string{
	"attempts":          {"INSERT", "SELECT", "UPDATE"},
	"campaign_stops":    {"SELECT"},
	"campaigns":         {"SELECT"},
	"cart_additions":    nil,
	"clarifications":    nil,
	"llm_calls":         nil,
	"messages":          {"SELECT", "UPDATE"},
	"orders":            nil,
	"people":            {"SELECT"},
	"provinces":         nil,
	"schema_migrations": nil,
	"send_places":       {"SELECT", "UPDATE"},
	"send_slots":        {"SELECT", "UPDATE"},
	"steady_clock":      {"SELECT", "UPDATE"},
}

// asWorker is asApp for the role of the worker.
func asWorker(t *testing.T, pool *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	config := pool.Config()
	config.ConnConfig.RuntimeParams["role"] = "campaign_worker"
	worker, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatalf("pool of the worker: %v", err)
	}
	t.Cleanup(worker.Close)
	return worker
}

// Row 5, from the catalog.
func TestTheWorkerHasOnlyTheRightsOfSending(t *testing.T) {
	t.Parallel()
	pool, _ := campaigns(t)

	var table, right string
	var granted bool
	got := map[string][]string{}
	forEachRow(t, pool, `
		SELECT c.relname, k.privilege_type,
			has_table_privilege(r.oid, c.oid, k.privilege_type) OR
			CASE WHEN k.privilege_type IN ('SELECT', 'INSERT', 'UPDATE', 'REFERENCES')
				THEN has_any_column_privilege(r.oid, c.oid, k.privilege_type) ELSE false END
		FROM pg_roles r, pg_class c, aclexplode(acldefault('r', c.relowner)) k
		WHERE r.rolname = 'campaign_worker' AND c.relnamespace = 'public'::regnamespace
			AND c.relkind IN ('r', 'p', 'v', 'm', 'f')
		ORDER BY 1, 2`,
		[]any{&table, &right, &granted},
		func() {
			got[table] = slices.Clip(got[table])
			if granted {
				got[table] = append(got[table], right)
			}
		})
	if !reflect.DeepEqual(got, workerRights) {
		t.Errorf("rights of campaign_worker = %v, want %v", got, workerRights)
	}

	var column string
	var changes []string
	forEachRow(t, pool, `SELECT a.attname::text FROM pg_roles r, pg_attribute a
		WHERE r.rolname = 'campaign_worker' AND a.attrelid = 'messages'::regclass AND a.attnum > 0
			AND NOT a.attisdropped AND has_column_privilege(r.oid, a.attrelid, a.attnum, 'UPDATE')
		ORDER BY 1`, []any{&column}, func() { changes = append(changes, column) })
	if want := []string{"attempt", "next_at", "reason", "state", "waiting"}; !slices.Equal(changes, want) {
		t.Errorf("the worker may change %v of a message, want %v", changes, want)
	}

	plain := queryInt(t, pool, `SELECT count(*) FROM pg_roles r
		WHERE rolname = 'campaign_worker'
			AND NOT (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls)
			AND NOT EXISTS (SELECT FROM pg_auth_members WHERE member = r.oid)
			AND NOT EXISTS (SELECT FROM pg_shdepend
				WHERE refclassid = 'pg_authid'::regclass AND refobjid = r.oid AND deptype = 'o')
			AND NOT has_database_privilege(r.oid, current_database(), 'TEMPORARY')
			AND NOT has_schema_privilege(r.oid, 'public', 'CREATE')`)
	if plain != 1 {
		t.Error("want a role campaign_worker with no server rights that can create nothing")
	}
}

// Row 5, tried.
func TestTheWorkerCanSendAndNothingElse(t *testing.T) {
	t.Parallel()
	f, _ := approved(t)
	worker := asWorker(t, f.pool)

	for _, statement := range []string{
		"SELECT brief, send_key, approved_at FROM campaigns",
		"SELECT sms_permission FROM people",
		"SELECT FROM messages FOR UPDATE SKIP LOCKED",
		"UPDATE messages SET state = 'sending', attempt = 1, next_at = now(), reason = 'r'",
		"INSERT INTO attempts (message_id, number, leased_at) SELECT id, 1, now() FROM messages",
		"UPDATE attempts SET sent_at = now(), ended_at = now(), outcome = 'accepted', reason = ''",
		"SELECT reason FROM attempts",
		"SELECT sent_at FROM attempts",
		"SELECT leased_at FROM attempts",
		"SELECT next_at FROM send_slots FOR UPDATE",
		"UPDATE send_slots SET next_at = now()",
		"SELECT FROM send_places FOR UPDATE SKIP LOCKED",
		"UPDATE send_places SET held_until = now(), late_until = now(), token = 1",
	} {
		if err := try(t, worker, statement); err != nil {
			t.Errorf("%s: %v, want it allowed", statement, err)
		}
	}

	forbidden := []string{
		"UPDATE campaigns SET brief = 'b'",
		"UPDATE campaigns SET sms_text = 'b'",
		"UPDATE campaigns SET approved_at = now()",
		"INSERT INTO campaigns (brief) VALUES ('b')",
		"INSERT INTO messages (campaign_id, person_id, channel, address, body) VALUES (1, 4, 'sms', '+9', 'a')",
		"UPDATE messages SET body = 'b'",
		"UPDATE messages SET address = 'b'",
		"UPDATE people SET sms_permission = true",
		"SELECT FROM orders",
		"SELECT FROM cart_additions",
		"INSERT INTO send_slots (channel) VALUES ('sms')",
		"CREATE TABLE made (x int)",
		"INSERT INTO send_places (channel, place) VALUES ('sms', 61)",
		"UPDATE send_places SET channel = 'email'",
		"UPDATE send_places SET place = 61",
		"DELETE FROM send_places",
		"TRUNCATE send_places CASCADE",
	}
	for _, table := range []string{"campaigns", "people", "messages", "attempts", "send_slots"} {
		forbidden = append(forbidden, "DELETE FROM "+table, "TRUNCATE "+table+" CASCADE")
	}
	for _, statement := range forbidden {
		var refused *pgconn.PgError
		if err := try(t, worker, statement); !errors.As(err, &refused) || refused.Code != "42501" {
			t.Errorf("%s: %v, want it refused for the worker", statement, err)
		}
	}
}

// Row 5: the queue and its records are not for the app.
func TestTheAppCannotTouchTheQueue(t *testing.T) {
	t.Parallel()
	f, _ := approved(t)
	app := asApp(t, f.pool)
	for _, statement := range []string{
		"UPDATE messages SET state = 'sending'",
		"UPDATE messages SET attempt = 1",
		"UPDATE messages SET next_at = now()",
		"UPDATE messages SET reason = 'r'",
		"SELECT reason FROM attempts",
		"SELECT sent_at FROM attempts",
		"SELECT leased_at FROM attempts",
		"INSERT INTO attempts (message_id, number, leased_at) VALUES (1, 1, now())",
		"UPDATE attempts SET outcome = 'accepted'",
		"DELETE FROM attempts",
		"SELECT FROM send_slots",
		"UPDATE send_slots SET next_at = now()",
		"DELETE FROM send_slots",
		"SELECT FROM send_places",
		"UPDATE send_places SET held_until = '-infinity'",
		"DELETE FROM send_places",
	} {
		var refused *pgconn.PgError
		if err := try(t, app, statement); !errors.As(err, &refused) || refused.Code != "42501" {
			t.Errorf("%s: %v, want it refused for the app", statement, err)
		}
	}
}

// Row 5: one row for each channel, so that there is one time to take.
func TestEveryChannelHasOneSlotRow(t *testing.T) {
	t.Parallel()
	pool, _ := campaigns(t)
	var channel string
	var got []string
	forEachRow(t, pool, "SELECT channel FROM send_slots ORDER BY channel", []any{&channel},
		func() { got = append(got, channel) })
	if want := []string{"email", "sms"}; !slices.Equal(got, want) {
		t.Errorf("slot rows of %v, want %v", got, want)
	}
	for _, c := range []string{"sms", "email"} {
		if err := try(t, pool, "INSERT INTO send_slots (channel) VALUES ($1)", c); err == nil {
			t.Errorf("a second slot row for %s", c)
		}
	}
}
