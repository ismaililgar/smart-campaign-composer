package db_test

// What was approved stays: the key of a campaign, its messages and their states.

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/segment"
)

// approved is an approved campaign with four messages: SMS and email of person
// 1, email of person 2 and SMS of person 3. Person 4 is not in its list.
func approved(t *testing.T) (fixture, int64) {
	t.Helper()
	f, id := approvable(t, "a brief")
	if _, err := f.store.Approve(context.Background(), id, seen(t, f.store, id), now); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if n := queryInt(t, f.pool, "SELECT count(*) FROM messages WHERE state = 'queued'"); n != 4 {
		t.Fatalf("the approval queued %d messages, want 4", n)
	}
	return f, id
}

// try runs a statement in a transaction that is always rolled back, so that one
// that is let through does not change what the next one finds.
func try(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) error {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, sql, args...)
	return err
}

func sendKey(t *testing.T, pool *pgxpool.Pool, id int64) string {
	t.Helper()
	var key string
	err := pool.QueryRow(context.Background(), "SELECT send_key::text FROM campaigns WHERE id = $1", id).Scan(&key)
	if err != nil {
		t.Fatalf("read the send key of campaign %d: %v", id, err)
	}
	return key
}

// Row 1.
func TestCampaignsNeverShareASendKeyAlsoWhenTheNumbersStartOver(t *testing.T) {
	t.Parallel()
	pool, store := campaigns(t)
	first, second := create(t, store, "a brief"), create(t, store, "a brief")
	keys := []string{sendKey(t, pool, first.ID), sendKey(t, pool, second.ID)}

	exec(t, pool, "TRUNCATE campaigns RESTART IDENTITY CASCADE")
	again := create(t, store, "a brief")
	if again.ID != first.ID {
		t.Fatalf("number %d after starting over, want %d again", again.ID, first.ID)
	}
	keys = append(keys, sendKey(t, pool, again.ID))

	slices.Sort(keys)
	if len(slices.Compact(slices.Clone(keys))) != 3 {
		t.Errorf("keys of three campaigns = %v, want all different", keys)
	}
	if n := queryInt(t, pool, `SELECT count(*) FROM information_schema.columns
		WHERE table_name = 'campaigns' AND column_name = 'send_key' AND data_type = 'uuid'`); n != 1 {
		t.Error("want campaigns.send_key of type uuid")
	}
}

// Row 1.
func TestTheAppCanNeitherChooseNorChangeTheSendKey(t *testing.T) {
	t.Parallel()
	pool, store := campaigns(t)
	create(t, store, "a brief")
	app := asApp(t, pool)
	for _, statement := range []string{
		"INSERT INTO campaigns (brief, send_key) VALUES ('b', '00000000-0000-0000-0000-000000000001')",
		"UPDATE campaigns SET send_key = '00000000-0000-0000-0000-000000000001'",
	} {
		var refused *pgconn.PgError
		if err := try(t, app, statement); !errors.As(err, &refused) || refused.Code != "42501" {
			t.Errorf("%s: %v, want it refused for the app", statement, err)
		}
	}
}

// Rows 1 and 2: campaigns approved before the migration get keys as well, and
// their messages wait, untouched.
func TestMigrationGivesEveryExistingCampaignItsOwnKey(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	exec(t, pool, "CREATE TABLE schema_migrations (name text PRIMARY KEY)")
	for _, name := range []string{"001_people", "002_name_needs_letter", "003_app_role", "004_campaigns",
		"005_request_key", "006_content_approval"} {
		file := "migrations/" + name + ".sql"
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		exec(t, pool, string(sql))
		exec(t, pool, "INSERT INTO schema_migrations (name) VALUES ('"+file+"')")
	}
	exec(t, pool, `
		INSERT INTO people VALUES (1, 'Ayşe', 'Yılmaz', 'Van', 'a@example.com', '+900000000001', true, true, now());
		INSERT INTO campaigns (brief) VALUES ('a'), ('b'), ('c');
		INSERT INTO messages (campaign_id, person_id, channel, address, body)
			VALUES (1, 1, 'sms', '+900000000001', 'x'), (2, 1, 'sms', '+900000000001', 'y');
		UPDATE campaigns SET approved_at = now() WHERE id IN (1, 2)`)

	migrateOnly(t, pool)

	keys := map[string]bool{}
	for id := range int64(3) {
		keys[sendKey(t, pool, id+1)] = true
	}
	if len(keys) != 3 {
		t.Errorf("%d different keys for 3 campaigns", len(keys))
	}
	if n := queryInt(t, pool, `SELECT count(*) FROM messages
		WHERE state = 'queued' AND attempt = 0 AND next_at IS NULL AND body IN ('x', 'y')`); n != 2 {
		t.Errorf("%d of the 2 earlier messages wait untouched", n)
	}
}

// Row 2: every column but the five of the queue is content.
func TestTheContentOfAnApprovedMessageCannotBeChangedByTheOwner(t *testing.T) {
	t.Parallel()
	f, _ := approved(t)
	other := readyCampaign(t, f.store, "another brief", segment.Everyone())
	// Without the limits of a channel only the protection can refuse a change of it.
	exec(t, f.pool, "ALTER TABLE messages DROP CONSTRAINT messages_sms, DROP CONSTRAINT messages_email")

	changes := map[string]any{
		"id": nil, "campaign_id": other.ID, "person_id": 4, "channel": "email", "address": "+901111111111",
		"subject": "another", "body": "another", "created_at": now.Add(-time.Hour),
	}
	queueColumns := []string{"state", "attempt", "next_at", "reason", "waiting"}
	var columns []string
	var column string
	forEachRow(t, f.pool, `SELECT column_name::text FROM information_schema.columns
		WHERE table_name = 'messages' ORDER BY ordinal_position`, []any{&column},
		func() { columns = append(columns, column) })
	for _, c := range queueColumns {
		if !slices.Contains(columns, c) {
			t.Errorf("messages has no column %s", c)
		}
	}
	const one = " WHERE person_id = 3 AND channel = 'sms'"
	for _, c := range columns {
		if slices.Contains(queueColumns, c) {
			continue
		}
		value, known := changes[c]
		if !known {
			t.Errorf("column %s: no change to try", c)
			continue
		}
		var err error
		if value == nil {
			err = try(t, f.pool, "UPDATE messages SET "+c+" = DEFAULT"+one)
		} else {
			err = try(t, f.pool, "UPDATE messages SET "+c+" = $1"+one, value)
		}
		if err == nil {
			t.Errorf("the owner changed %s of an approved message", c)
		}
	}
	// The queue itself moves.
	exec(t, f.pool, "UPDATE messages SET state = 'sending', attempt = 1, next_at = now(), reason = 'r'"+one)
}

// Row 2.
func TestApprovedMessagesCannotBeRemovedByTheOwner(t *testing.T) {
	t.Parallel()
	f, _ := approved(t)
	for _, statement := range []string{
		"DELETE FROM messages",
		"DELETE FROM messages WHERE person_id = 3",
		"TRUNCATE messages CASCADE",
		"TRUNCATE people CASCADE",
		"TRUNCATE campaigns CASCADE",
		"TRUNCATE campaigns RESTART IDENTITY CASCADE",
		"DELETE FROM people WHERE id = 3",
		"DELETE FROM campaigns",
	} {
		if err := try(t, f.pool, statement); err == nil {
			t.Errorf("%s: the owner removed approved messages", statement)
		}
	}
}

// Row 2: fixtures and a fresh installation empty tables that hold no message.
func TestAnEmptyMessagesTableCanStillBeEmptied(t *testing.T) {
	t.Parallel()
	f, _ := approvable(t, "a brief")
	exec(t, f.pool, "TRUNCATE messages CASCADE")
	exec(t, f.pool, "TRUNCATE people CASCADE")
	exec(t, f.pool, "TRUNCATE campaigns RESTART IDENTITY CASCADE")
}

// Row 3: every pair of states. A state is reached along the arrows.
func TestAMessageMovesOnlyAlongTheArrows(t *testing.T) {
	t.Parallel()
	f, _ := approved(t)
	ctx := context.Background()
	final := []string{"sent", "failed", "skipped", "uncertain"}
	states := append([]string{"queued", "sending"}, final...)
	const set = "UPDATE messages SET state = $1 WHERE person_id = 3"

	for _, from := range states {
		var path []string
		if from != "queued" {
			path = []string{"sending"}
		}
		if slices.Contains(final, from) {
			path = append(path, from)
		}
		for _, to := range states {
			// A message that is being sent is taken again after its lease.
			if from == to && from != "sending" {
				continue
			}
			allowed := from == "queued" && to == "sending" ||
				from == "sending" && (to == "sending" || slices.Contains(final, to))
			tx, err := f.pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			// Also when a step fails: the pool cannot close over an open transaction.
			defer tx.Rollback(ctx)
			for _, step := range path {
				if _, err := tx.Exec(ctx, set, step); err != nil {
					t.Fatalf("bring a message to %s: %s: %v", from, step, err)
				}
			}
			_, err = tx.Exec(ctx, set, to)
			if allowed && err != nil {
				t.Errorf("%s to %s: %v, want it allowed", from, to, err)
			}
			if !allowed && err == nil {
				t.Errorf("%s to %s is allowed, want it refused", from, to)
			}
			tx.Rollback(ctx)
		}
	}
}

const addMessage = `INSERT INTO messages (campaign_id, person_id, channel, address, subject, body)
	VALUES ($1, 4, 'sms', '+900000000004', '', 'a')`

// Row 4.
func TestNoMessageIsAddedToAnApprovedCampaign(t *testing.T) {
	t.Parallel()
	f, id := approved(t)
	for who, pool := range map[string]*pgxpool.Pool{"the app": asApp(t, f.pool), "the owner": f.pool} {
		if err := try(t, pool, addMessage, id); err == nil {
			t.Errorf("%s added a message to an approved campaign", who)
		}
	}
	// Nor moved into it from a campaign that is not approved yet.
	other := readyCampaign(t, f.store, "another brief", segment.Everyone())
	if _, err := f.pool.Exec(context.Background(), addMessage, other.ID); err != nil {
		t.Fatalf("add a message to a campaign that is not approved: %v", err)
	}
	if err := try(t, f.pool, "UPDATE messages SET campaign_id = $1 WHERE campaign_id = $2", id, other.ID); err == nil {
		t.Error("a message was moved into an approved campaign")
	}
}

// Row 4, at once: the message arrives while the approval is not committed yet.
func TestNoMessageSlipsInWhileTheApprovalCommits(t *testing.T) {
	t.Parallel()
	f, id := approvable(t, "a brief")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	approval, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer approval.Rollback(context.Background())
	for _, statement := range []string{
		"SELECT FROM campaigns WHERE id = $1 FOR UPDATE",
		"UPDATE campaigns SET approved_at = now() WHERE id = $1",
	} {
		if _, err := approval.Exec(ctx, statement, id); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	added := make(chan error, 1)
	go func() {
		_, err := f.pool.Exec(ctx, addMessage, id)
		added <- err
	}()
	// Commit once the insert waits for the approval, or has ended without waiting.
	for len(added) == 0 && queryInt(t, f.pool, `SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 0 {
		if ctx.Err() != nil {
			t.Fatal("the insert neither ended nor waited")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := approval.Commit(ctx); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if err := <-added; err == nil {
		t.Error("a message was added to the campaign that was being approved")
	}
}

// Row 4. Pinning: an approval that takes no lock of its own before it writes, so
// that the check of the foreign key does not wait for it.
func TestNoMessageSlipsInWhileAPlainUpdateApproves(t *testing.T) {
	t.Parallel()
	f, id := approvable(t, "a brief")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	approval, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer approval.Rollback(context.Background())
	if _, err := approval.Exec(ctx, "UPDATE campaigns SET approved_at = now() WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	added := make(chan error, 1)
	go func() {
		_, err := f.pool.Exec(ctx, addMessage, id)
		added <- err
	}()
	for len(added) == 0 && queryInt(t, f.pool, `SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 0 {
		if ctx.Err() != nil {
			t.Fatal("the insert neither ended nor waited")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := approval.Commit(ctx); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if err := <-added; err == nil {
		t.Error("a message was added to the campaign that was being approved")
	}
}
