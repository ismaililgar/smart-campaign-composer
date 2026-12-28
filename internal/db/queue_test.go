package db_test

// A message is held by one worker.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// queued is an approved campaign for that many people, each with an SMS and an
// email, and the queue of a worker.
func queued(t *testing.T, people int) (fixture, *db.Queue) {
	t.Helper()
	f := newFixture(t, make([]customer, people)...)
	approveCampaign(t, f, izmirCampaign(t, f, "a brief"))
	return f, db.NewQueue(asWorker(t, f.pool))
}

func approveCampaign(t *testing.T, f fixture, id int64) {
	t.Helper()
	if _, err := f.store.Approve(context.Background(), id, seen(t, f.store, id), now); err != nil {
		t.Fatalf("approve: %v", err)
	}
}

func take(t *testing.T, q *db.Queue, channel string, limit int) []db.Leased {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := q.Take(ctx, channel, limit)
	if err != nil {
		t.Fatalf("take %s: %v", channel, err)
	}
	return got
}

func takeOne(t *testing.T, q *db.Queue) db.Leased {
	t.Helper()
	got := take(t, q, "sms", 1)
	if len(got) != 1 {
		t.Fatalf("took %d messages, want 1", len(got))
	}
	return got[0]
}

func finish(t *testing.T, q *db.Queue, m db.Leased, r db.Result) bool {
	t.Helper()
	written, err := q.Finish(context.Background(), m, r)
	if err != nil {
		t.Fatalf("finish %+v: %v", r, err)
	}
	return written
}

// record is a message and its attempts as stored.
func record(t *testing.T, pool *pgxpool.Pool, id int64) string {
	t.Helper()
	var all string
	err := pool.QueryRow(context.Background(), `SELECT row_to_json(m)::text || coalesce((SELECT
		string_agg(row_to_json(a)::text, '' ORDER BY a.number) FROM attempts a WHERE a.message_id = m.id), '')
		FROM messages m WHERE id = $1`, id).Scan(&all)
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func holds(t *testing.T, pool *pgxpool.Pool, condition string, id int64) bool {
	t.Helper()
	return queryInt(t, pool, fmt.Sprintf("SELECT count(*) FROM messages m WHERE id = %d AND %s", id, condition)) == 1
}

// leaseEnds moves the end of the lease to that far from now.
func leaseEnds(t *testing.T, pool *pgxpool.Pool, id int64, from string) {
	t.Helper()
	exec(t, pool, fmt.Sprintf("UPDATE messages SET next_at = now() + interval '%s' WHERE id = %d", from, id))
}

// Rows 6 and 7: two campaigns, so that 12 SMS wait.
func TestTakeHandsOutTheOldestWithItsOwnTextAndRecordsTheAttempt(t *testing.T) {
	t.Parallel()
	f, q := queued(t, 6)
	second := readyCampaign(t, f.store, "another brief", segment.Everyone()).ID
	produce(t, f.store, second, newTexts, "")
	approveCampaign(t, f, second)

	first := take(t, q, "sms", 10)
	rest := take(t, q, "sms", 10)
	if len(first) != 10 || len(rest) != 2 || len(take(t, q, "sms", 10)) != 0 {
		t.Fatalf("took %d, then %d; want 10, then 2, then none", len(first), len(rest))
	}
	var ids []int64
	for _, m := range append(first, rest...) {
		ids = append(ids, m.ID)
		var want db.Leased
		var state string
		err := f.pool.QueryRow(context.Background(), `SELECT m.id, m.attempt,
			c.send_key || ':' || m.person_id || ':' || m.channel, m.channel, m.address, m.subject, m.body, m.state
			FROM messages m JOIN campaigns c ON c.id = m.campaign_id WHERE m.id = $1`, m.ID).Scan(
			&want.ID, &want.Attempt, &want.Key, &want.Channel, &want.Address, &want.Subject, &want.Body, &state)
		if err != nil {
			t.Fatal(err)
		}
		if m != want || m.Attempt != 1 || state != "sending" {
			t.Errorf("leased %+v, stored %+v in state %s", m, want, state)
		}
		// The lease is 60 s by the clock of the database, and the attempt is there
		// before anything can leave.
		if !holds(t, f.pool, `next_at - now() BETWEEN interval '50 seconds' AND interval '60 seconds'
			AND (SELECT count(*) FROM attempts a WHERE a.message_id = m.id AND a.number = 1
				AND a.outcome IS NULL AND a.sent_at IS NULL AND a.ended_at IS NULL
				AND abs(extract(epoch FROM m.next_at - a.leased_at) - 60) < 1) = 1`, m.ID) {
			t.Errorf("message %d: %s", m.ID, record(t, f.pool, m.ID))
		}
	}
	all := queryInt(t, f.pool, "SELECT count(*) FROM messages WHERE channel = 'sms'")
	if !slices.IsSorted(ids) || len(slices.Compact(slices.Clone(ids))) != all {
		t.Errorf("taken %v, want the %d SMS oldest first", ids, all)
	}
	if n := queryInt(t, f.pool, "SELECT count(*) FROM messages WHERE channel = 'email' AND state = 'queued'"); n != 12 {
		t.Errorf("%d emails wait, want all 12", n)
	}
	if got := take(t, q, "email", 1); len(got) != 1 || got[0].Channel != "email" || got[0].Subject == "" {
		t.Errorf("an email: %+v", got)
	}
}

// Row 6: what is due.
func TestTakeLeavesWhatIsNotDue(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		state, next string // next is from now; "": none
		due         bool
	}{
		"queued":                       {"queued", "", true},
		"queued for later":             {"queued", "5 seconds", false},
		"lease just over":              {"sending", "-1 millisecond", true},
		"lease not over":               {"sending", "5 seconds", false},
		"as far ahead as a lease":      {"sending", "59 seconds", false},
		"further ahead than any lease": {"sending", "61 seconds", true},
		"sent":                         {"sent", "-1 hour", false},
		"failed":                       {"failed", "", false},
		"skipped":                      {"skipped", "-1 hour", false},
		"uncertain":                    {"uncertain", "2 hours", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q := queued(t, 1)
			if c.state != "queued" {
				exec(t, f.pool, "UPDATE messages SET state = 'sending', attempt = 1")
				exec(t, f.pool, "UPDATE messages SET state = '"+c.state+"'")
			}
			if c.next != "" {
				exec(t, f.pool, "UPDATE messages SET next_at = now() + interval '"+c.next+"'")
			}
			if got := take(t, q, "sms", 10); len(got) == 1 != c.due {
				t.Errorf("took %d messages, due: %t", len(got), c.due)
			}
		})
	}
}

// Row 6: only an approved campaign is sent.
func TestTakeLeavesAMessageOfACampaignThatIsNotApproved(t *testing.T) {
	t.Parallel()
	f, id := approvable(t, "a brief")
	if _, err := f.pool.Exec(context.Background(), addMessage, id); err != nil {
		t.Fatal(err)
	}
	if got := take(t, db.NewQueue(asWorker(t, f.pool)), "sms", 10); len(got) != 0 {
		t.Errorf("took %+v", got)
	}
}

// Rows 6 and 7: the message and its attempt are one write.
func TestTakeWithoutARecordOfTheAttemptTakesNothing(t *testing.T) {
	t.Parallel()
	f, q := queued(t, 1)
	exec(t, f.pool, "ALTER TABLE attempts ADD CONSTRAINT none CHECK (false)")
	if got, err := q.Take(context.Background(), "sms", 10); err == nil || len(got) != 0 {
		t.Errorf("took %d, error %v; want an error and nothing", len(got), err)
	}
	if n := queryInt(t, f.pool, "SELECT count(*) FROM messages WHERE state <> 'queued' OR attempt <> 0"); n != 0 {
		t.Errorf("%d messages changed without their attempt", n)
	}
}

// Row 6: 20 takers at once, and a row that someone else holds.
func TestAMessageGoesToOneOfManyTakers(t *testing.T) {
	t.Parallel()
	f, _ := queued(t, 60)
	config := asWorker(t, f.pool).Config()
	config.MaxConns = 20
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	q := db.NewQueue(pool)

	ctx := context.Background()
	held, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Rollback(ctx)
	var locked int64
	err = held.QueryRow(ctx, "SELECT id FROM messages WHERE channel = 'sms' ORDER BY id LIMIT 1 FOR UPDATE").Scan(&locked)
	if err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	taken := map[int64]int{}
	start := make(chan struct{})
	for range 20 {
		wg.Go(func() {
			<-start
			for {
				ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
				got, err := q.Take(ctx, "sms", 3)
				cancel()
				if err != nil {
					t.Errorf("take beside a locked row: %v", err)
				}
				if len(got) == 0 {
					return
				}
				mu.Lock()
				for _, m := range got {
					taken[m.ID]++
				}
				mu.Unlock()
			}
		})
	}
	close(start)
	wg.Wait()
	for id, times := range taken {
		if times != 1 || id == locked {
			t.Errorf("message %d taken %d times", id, times)
		}
	}
	if len(taken) != 59 {
		t.Errorf("%d messages taken, want the 59 that nobody holds", len(taken))
	}
	held.Rollback(ctx)
	if m := takeOne(t, q); m.ID != locked || m.Attempt != 1 {
		t.Errorf("after the lock: %+v", m)
	}
}

// Rows 6 and 8: the clock of the database jumps.
func TestALeaseWhenTheClockOfTheDatabaseJumps(t *testing.T) {
	t.Parallel()
	f, _ := queued(t, 1)
	exec(t, f.pool, `CREATE SCHEMA moved;
		CREATE TABLE moved.clock (ahead interval);
		INSERT INTO moved.clock VALUES ('0');
		CREATE FUNCTION moved.clock_timestamp() RETURNS timestamptz LANGUAGE sql VOLATILE
			AS 'SELECT pg_catalog.clock_timestamp() + ahead FROM moved.clock';
		CREATE FUNCTION moved.now() RETURNS timestamptz LANGUAGE sql STABLE
			AS 'SELECT pg_catalog.now() + ahead FROM moved.clock';
		GRANT USAGE ON SCHEMA moved TO campaign_worker;
		GRANT SELECT ON moved.clock TO campaign_worker`)
	config := asWorker(t, f.pool).Config()
	config.ConnConfig.RuntimeParams["search_path"] = "moved, pg_catalog, public"
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	q := db.NewQueue(pool)

	early := takeOne(t, q)
	exec(t, f.pool, "UPDATE moved.clock SET ahead = '1 hour'")
	if finish(t, q, early, db.Result{State: "sent", Outcome: "accepted"}) {
		t.Error("a result was written after the clock passed the lease")
	}
	if m := takeOne(t, q); m.Attempt != 2 {
		t.Errorf("after the clock went forward: attempt %d", m.Attempt)
	}
	exec(t, f.pool, "UPDATE moved.clock SET ahead = '0'")
	if m := takeOne(t, q); m.Attempt != 3 {
		t.Errorf("after the clock was set back: attempt %d", m.Attempt)
	}
	if !holds(t, f.pool, "next_at - pg_catalog.now() <= interval '60 seconds'", early.ID) {
		t.Error("the new lease still ends an hour late")
	}
}

// Row 8.
func TestFinishWritesTheResultOfTheHolder(t *testing.T) {
	t.Parallel()
	for name, r := range map[string]db.Result{
		"accepted":      {State: "sent", Outcome: "accepted", SentAgo: 2 * time.Second},
		"refused":       {State: "failed", Outcome: "refused", Reason: "bad address", SentAgo: time.Second},
		"no permission": {State: "skipped", Outcome: "no_permission", Reason: "no permission"},
		"unsure":        {State: "uncertain", Outcome: "no_permission", Reason: "may have arrived"},
		"not final":     {Outcome: "rate_limited", Reason: "429", SentAgo: time.Second, Wait: 30 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q := queued(t, 1)
			m := takeOne(t, q)
			if !finish(t, q, m, r) {
				t.Fatal("not written")
			}
			state, reason := string(r.State), r.Reason
			if r.State == "" {
				state, reason = "sending", ""
				if !holds(t, f.pool, `attempt = 1 AND (SELECT m.next_at - a.ended_at FROM attempts a WHERE a.message_id = m.id)
					BETWEEN interval '29.9 seconds' AND interval '30.1 seconds'`, m.ID) {
					t.Errorf("the next try is not the given wait after the result: %s", record(t, f.pool, m.ID))
				}
			}
			var got [4]string
			var ago *float64
			var ended bool
			err := f.pool.QueryRow(context.Background(), `SELECT m.state, m.reason, a.outcome, a.reason,
				extract(epoch FROM a.ended_at - a.sent_at)::float8,
				a.ended_at BETWEEN a.leased_at AND clock_timestamp()
				FROM messages m JOIN attempts a ON a.message_id = m.id WHERE m.id = $1`, m.ID).Scan(
				&got[0], &got[1], &got[2], &got[3], &ago, &ended)
			if err != nil {
				t.Fatalf("read the result: %v: %s", err, record(t, f.pool, m.ID))
			}
			if want := [4]string{state, reason, r.Outcome, r.Reason}; got != want || !ended {
				t.Errorf("state, reason, outcome, reason of the attempt = %q, ended %t; want %q", got, ended, want)
			}
			switch {
			case r.SentAgo == 0 && ago != nil:
				t.Errorf("sent_at is set though nothing was sent")
			case r.SentAgo != 0 && (ago == nil || *ago < r.SentAgo.Seconds()-0.5 || *ago > r.SentAgo.Seconds()+0.5):
				t.Errorf("sent_at is not %s before the end: %s", r.SentAgo, record(t, f.pool, m.ID))
			}
		})
	}
}

// Row 8: a late result changes nothing.
func TestALateResultIsNotWritten(t *testing.T) {
	t.Parallel()
	f, q := queued(t, 1)
	late := db.Result{State: "failed", Outcome: "refused", Reason: "late", SentAgo: time.Second}
	refused := func(when string, m db.Leased) {
		t.Helper()
		for _, r := range []db.Result{late, {Outcome: "unknown", Reason: "late"}} {
			before := record(t, f.pool, m.ID)
			if finish(t, q, m, r) {
				t.Errorf("%s: written", when)
			}
			if after := record(t, f.pool, m.ID); after != before {
				t.Errorf("%s: changed to %s, was %s", when, after, before)
			}
		}
	}

	first := takeOne(t, q)
	leaseEnds(t, f.pool, first.ID, "-1 millisecond")
	refused("after the lease", first)
	second := takeOne(t, q)
	refused("after another took over", first)
	if !finish(t, q, second, db.Result{State: "sent", Outcome: "accepted"}) {
		t.Error("the holder could not write")
	}
	refused("already final, by the one before", first)
	refused("the same holder again", second)
}

// Row 8: the same result from many at once.
func TestOneOfManyResultsIsWritten(t *testing.T) {
	t.Parallel()
	_, q := queued(t, 1)
	m := takeOne(t, q)
	var mu sync.Mutex
	var wg sync.WaitGroup
	written := 0
	for range 10 {
		wg.Go(func() {
			ok, err := q.Finish(context.Background(), m, db.Result{State: "sent", Outcome: "accepted"})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				t.Errorf("finish: %v", err)
			}
			if ok {
				written++
			}
		})
	}
	wg.Wait()
	if written != 1 {
		t.Errorf("%d of 10 were written, want 1", written)
	}
}

// Row 5: the app may queue a message but not say where it stands.
func TestTheAppQueuesOnlyTheContentOfAMessage(t *testing.T) {
	t.Parallel()
	f, id := approvable(t, "a brief")
	app := asApp(t, f.pool)
	for column, value := range map[string]string{
		"state": "'sent'", "attempt": "1", "next_at": "now()", "reason": "'r'", "created_at": "now()",
	} {
		err := try(t, app, `INSERT INTO messages (campaign_id, person_id, channel, address, subject, body, `+
			column+`) VALUES ($1, 4, 'sms', '+9', '', 'a', `+value+`)`, id)
		var refused *pgconn.PgError
		if !errors.As(err, &refused) || refused.Code != "42501" {
			t.Errorf("%s: %v, want it refused for the app", column, err)
		}
	}
}

func approvedNothing(t *testing.T, f fixture, id int64, err error) {
	t.Helper()
	if err == nil {
		t.Error("approved with a message it did not queue")
	}
	got := queryInt(t, f.pool, fmt.Sprintf(`SELECT count(*) * 10 +
		(SELECT count(*) FROM campaigns WHERE id = %d AND approved_at IS NOT NULL)
		FROM messages WHERE campaign_id = %d`, id, id))
	if got != 10 {
		t.Errorf("messages and approvals = %d, %d; want the 1 added by hand and no approval", got/10, got%10)
	}
}

// Row 4: a worker gets only what the approval queued.
func TestAMessageAddedBeforeTheApprovalStopsIt(t *testing.T) {
	t.Parallel()
	f, id := approvable(t, "a brief")
	a := seen(t, f.store, id)
	// Person 4 is not in the list of the campaign.
	if _, err := asApp(t, f.pool).Exec(context.Background(), addMessage, id); err != nil {
		t.Fatal(err)
	}
	_, err := f.store.Approve(context.Background(), id, a, now)
	approvedNothing(t, f, id, err)
}

// Row 4, at once: the message commits while the approval waits for it.
func TestAMessageThatArrivesDuringTheApprovalStopsIt(t *testing.T) {
	t.Parallel()
	f, id := approvable(t, "a brief")
	a := seen(t, f.store, id)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	added, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer added.Rollback(context.Background())
	if _, err := added.Exec(ctx, addMessage, id); err != nil {
		t.Fatal(err)
	}

	approval := make(chan error, 1)
	go func() {
		_, err := f.store.Approve(ctx, id, a, now)
		approval <- err
	}()
	for len(approval) == 0 && queryInt(t, f.pool, `SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 0 {
		if ctx.Err() != nil {
			t.Fatal("the approval neither ended nor waited")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := added.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	approvedNothing(t, f, id, <-approval)
}

// Row 6: the clock of the database is set back a little just after a take.
func TestALeaseALittleFurtherAheadThan60SecondsIsNotTaken(t *testing.T) {
	t.Parallel()
	f, q := queued(t, 1)
	m := takeOne(t, q)
	exec(t, f.pool, "UPDATE messages SET next_at = next_at + interval '400 milliseconds' WHERE state = 'sending'")
	if got := take(t, q, "sms", 10); len(got) != 0 {
		t.Errorf("a second worker took message %d, attempt %d, while the first holds it: %s",
			got[0].ID, got[0].Attempt, record(t, f.pool, m.ID))
	}
}

// Row 8. Pinning: after a result that is not final the message and its lease stay
// as they were, so only the record of the attempt says that it has its result.
func TestASecondResultOfAnAttemptThatIsNotFinalIsNotWritten(t *testing.T) {
	t.Parallel()
	f, q := queued(t, 1)
	m := takeOne(t, q)
	if !finish(t, q, m, db.Result{Outcome: "unknown", Reason: "timeout", SentAgo: time.Second}) {
		t.Fatal("not written")
	}
	before := record(t, f.pool, m.ID)
	for name, r := range map[string]db.Result{
		"another that is not final": {Outcome: "rate_limited", Reason: "429"},
		"a final one":               {State: "sent", Outcome: "accepted"},
	} {
		if finish(t, q, m, r) {
			t.Errorf("%s: written", name)
		}
		if after := record(t, f.pool, m.ID); after != before {
			t.Errorf("%s: changed to %s, was %s", name, after, before)
		}
	}
}
