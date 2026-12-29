package db_test

// A stopped campaign: what the stop cancels itself, what a worker closes, the
// stop at the same time as the queue, and that it cannot be undone.

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// stopped stops a campaign and returns what Stop says about it.
func stopped(t *testing.T, store *db.Store, id int64) db.Progress {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	p, err := store.Stop(ctx, id)
	if err != nil {
		t.Errorf("stop: %v", err)
	}
	return p
}

// byState is the messages of a database, as "cancelled 2, sending 1".
func byState(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var s string
	err := pool.QueryRow(context.Background(), `SELECT string_agg(state || ' ' || n, ', ' ORDER BY state)
		FROM (SELECT state, count(*) AS n FROM messages GROUP BY state) s`).Scan(&s)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Rows 18 and 19: every kind of earlier attempt of a message that is held when
// its campaign is stopped. Stopped is the first cause; what may have arrived is
// asked about first.
func TestWhatTheCheckFindsAfterAStop(t *testing.T) {
	t.Parallel()
	ago := func(outcome string, d time.Duration) past { return past{outcome, d} }
	const later = 5 * time.Minute
	for name, c := range map[string]struct {
		earlier   []past
		withdrawn bool
		verdict   db.Verdict
	}{
		"none":                     {verdict: db.Close},
		"none, no permission":      {withdrawn: true, verdict: db.Close},
		"429":                      {earlier: []past{ago("rate_limited", later)}, verdict: db.Close},
		"429, hour over":           {earlier: []past{ago("rate_limited", 61*time.Minute)}, verdict: db.Close},
		"no permission before":     {earlier: []past{ago("no_permission", later)}, verdict: db.Close},
		"not sent":                 {earlier: []past{ago("not_sent", later)}, verdict: db.Close},
		"crash":                    {earlier: []past{ago("", later)}, verdict: db.Ask},
		"no answer":                {earlier: []past{ago("unknown", later)}, verdict: db.Ask},
		"503":                      {earlier: []past{ago("unavailable", later)}, verdict: db.Ask},
		"accepted":                 {earlier: []past{ago("accepted", later)}, verdict: db.Ask},
		"refused":                  {earlier: []past{ago("refused", later)}, verdict: db.Ask},
		"asked, no record":         {earlier: []past{ago("unknown", later), ago("no_record", time.Minute)}, verdict: db.Ask},
		"asked, no answer":         {earlier: []past{ago("unknown", later), ago("no_answer", time.Minute)}, verdict: db.Ask},
		"asked, found":             {earlier: []past{ago("unknown", later), ago("found", time.Minute)}, verdict: db.Ask},
		"no answer, hour over":     {earlier: []past{ago("unknown", 61*time.Minute)}, verdict: db.Ask},
		"no answer, no permission": {earlier: []past{ago("unknown", later)}, withdrawn: true, verdict: db.Ask},
		"503 a second ago":         {earlier: []past{ago("unavailable", time.Second)}, verdict: db.Ask},
		"no answer 30 s ago":       {earlier: []past{ago("unknown", 30*time.Second)}, verdict: db.Ask},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q, m := tried(t, c.earlier...)
			if c.withdrawn {
				exec(t, f.pool, "UPDATE people SET sms_permission = false")
			}
			before := record(t, f.pool, m.ID)
			p := stopped(t, f.store, int64(queryInt(t, f.pool, "SELECT id FROM campaigns")))
			// The email was queued, the SMS is held: only the first is the stop's.
			// With an earlier request that may have arrived it is uncertain.
			uncertain := 0
			if slices.ContainsFunc(c.earlier, func(a past) bool {
				return a.outcome == "" || a.outcome == "unknown" || a.outcome == "unavailable"
			}) {
				uncertain = 1
			}
			if p.Cancelled != 1 || p.Sending != 1-uncertain || p.Uncertain != uncertain || p.Queued != 0 || !p.Stopped || p.Completed {
				t.Errorf("stop says %+v, want 1 cancelled, %d sending, %d uncertain, stopped", p, 1-uncertain, uncertain)
			}
			if after := record(t, f.pool, m.ID); after != before {
				t.Errorf("the stop changed the held message:\n%s\n%s", before, after)
			}
			d := decide(t, q, m)
			if d.Verdict != c.verdict {
				t.Fatalf("%q, want %q", d.Verdict, c.verdict)
			}
			if d.Final.State != "cancelled" {
				t.Fatalf("closed as %q, want cancelled", d.Final.State)
			}
			// The worker can write it.
			if !finish(t, q, m, d.Final) || byState(t, f.pool) != "cancelled 2" {
				t.Errorf("after the close: %s", byState(t, f.pool))
			}
		})
	}
}

// Rows 17 and 19: every state a message can be in when the stop comes. The
// stop cancels what is queued and makes what waits due; nothing else moves, and
// another campaign not at all.
func TestTheStopCancelsOnlyWhatIsQueued(t *testing.T) {
	t.Parallel()
	f := newFixture(t, make([]customer, 7)...)
	id := izmirCampaign(t, f, "a brief")
	approveCampaign(t, f, id)
	other := readyCampaign(t, f.store, "another brief", segment.Everyone()).ID
	produce(t, f.store, other, newTexts, "")
	approveCampaign(t, f, other)
	// SMS of person 1 stays queued.
	for person, state := range map[int]string{2: "sending", 3: "sending", 4: "sent", 5: "failed", 6: "skipped", 7: "uncertain"} {
		where := fmt.Sprintf(" WHERE campaign_id = %d AND channel = 'sms' AND person_id = %d", id, person)
		exec(t, f.pool, "UPDATE messages SET state = 'sending', attempt = 1, next_at = now() + interval '50 seconds'"+where)
		exec(t, f.pool, "UPDATE messages SET state = '"+state+"'"+where)
	}
	exec(t, f.pool, fmt.Sprintf(`UPDATE messages SET waiting = true, next_at = now() + interval '4 minutes'
		WHERE person_id = 3 AND channel = 'sms' AND campaign_id = %d`, id))
	var moved []int64 // what the stop may not touch
	var message int64
	forEachRow(t, f.pool, fmt.Sprintf(`SELECT id FROM messages WHERE campaign_id = %d OR state NOT IN ('queued', 'sending')
		OR state = 'sending' AND NOT waiting ORDER BY id`, other), []any{&message},
		func() { moved = append(moved, message) })
	all := func() (s string) {
		for _, m := range moved {
			s += record(t, f.pool, m)
		}
		return s
	}
	before := all()

	p := stopped(t, f.store, id)
	want := db.Progress{Sending: 2, Sent: 1, Failed: 1, Skipped: 1, Uncertain: 1, Cancelled: 8, Stopped: true}
	if p != want {
		t.Errorf("stop says %+v, want %+v", p, want)
	}
	if all() != before {
		t.Error("the stop changed a message that was held or final, or one of another campaign")
	}
	if n := queryInt(t, f.pool, fmt.Sprintf(`SELECT count(*) FROM messages WHERE campaign_id = %d AND person_id = 3
		AND channel = 'sms' AND state = 'sending' AND (next_at IS NULL OR next_at <= clock_timestamp())`, id)); n != 1 {
		t.Error("the waiting message is not due")
	}
	if c := readCampaign(t, f.store, id); c.Progress == nil || *c.Progress != want {
		t.Errorf("the campaign reads %+v, want %+v", c.Progress, want)
	}

	// A second stop has no effect.
	states := byState(t, f.pool)
	const at = "SELECT string_agg(campaign_id || ' ' || stopped_at, ',') FROM campaign_stops"
	var first, second string
	read := func(into *string) {
		if err := f.pool.QueryRow(context.Background(), "SELECT coalesce(("+at+"), '')").Scan(into); err != nil {
			t.Fatal(err)
		}
	}
	read(&first)
	again := stopped(t, f.store, id)
	read(&second)
	if first == "" || first != second || again != want || byState(t, f.pool) != states {
		t.Errorf("stopped again: %+v, rows %q then %q", again, first, second)
	}
}

// holdCommit makes the commit of a transaction that does event wait, until the
// returned function is called.
func holdCommit(t *testing.T, pool *pgxpool.Pool, event string) (release func()) {
	t.Helper()
	exec(t, pool, `CREATE FUNCTION hold_commit() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN PERFORM pg_advisory_xact_lock(1812); RETURN NULL; END $$`)
	exec(t, pool, `CREATE CONSTRAINT TRIGGER hold_commit AFTER `+event+`
		DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION hold_commit()`)
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback(context.Background()) })
	if _, err := tx.Exec(context.Background(), "SELECT pg_advisory_xact_lock(1812)"); err != nil {
		t.Fatal(err)
	}
	return func() { tx.Rollback(context.Background()) }
}

// beside runs do and returns once it has ended or as many sessions wait for a
// lock. ended is closed with its end.
func beside(t *testing.T, pool *pgxpool.Pool, waiters int, do func()) (ended chan struct{}) {
	t.Helper()
	ended = make(chan struct{})
	go func() { defer close(ended); do() }()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		select {
		case <-ended:
			return ended
		default:
		}
		if queryInt(t, pool, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`) >= waiters {
			break
		}
	}
	return ended
}

// Row 18 and path 13: the take of a message is committing when the stop comes,
// and the other way round.
func TestAStopAtTheMomentOfATake(t *testing.T) {
	t.Parallel()
	for name, takeFirst := range map[string]bool{"the take commits late": true, "the stop commits late": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q := queued(t, 4)
			id := int64(queryInt(t, f.pool, "SELECT id FROM campaigns"))
			var taken []db.Leased
			takes := func() { taken = take(t, q, "sms", 2) }
			stops := func() { stopped(t, f.store, id) }
			one, two := takes, stops
			event := "INSERT ON attempts"
			if !takeFirst {
				one, two, event = stops, takes, "INSERT ON campaign_stops"
			}
			release := holdCommit(t, f.pool, event)
			first := beside(t, f.pool, 1, one)
			second := beside(t, f.pool, 2, two)
			release()
			<-first
			<-second
			want := fmt.Sprintf("cancelled %d", 8-len(taken))
			if len(taken) > 0 {
				want += fmt.Sprintf(", sending %d", len(taken))
			}
			if got := byState(t, f.pool); got != want || takeFirst && len(taken) != 2 {
				t.Errorf("%d taken; %s, want %s", len(taken), got, want)
			}
			if got := take(t, q, "sms", 10); len(got) != 0 {
				t.Errorf("%d taken after the stop", len(got))
			}
			for _, m := range taken {
				if d := decide(t, q, m); d.Verdict != db.Close || d.Final.State != "cancelled" {
					t.Errorf("%q, %q; want close, cancelled", d.Verdict, d.Final.State)
				}
			}
		})
	}
}

// Row 18: the result of a request is committing when the stop comes, and the
// other way round. An accepted message is never "cancelled".
func TestAStopAtTheMomentOfAResult(t *testing.T) {
	t.Parallel()
	for name, result := range map[string]db.Result{
		"accepted":    {State: "sent", Outcome: "accepted", SentAgo: time.Millisecond},
		"unavailable": {Outcome: "unavailable", SentAgo: time.Millisecond, Wait: time.Minute},
	} {
		for order, resultFirst := range map[string]bool{"the result commits late": true, "the stop commits late": false} {
			t.Run(name+", "+order, func(t *testing.T) {
				t.Parallel()
				f, q := queued(t, 2)
				id := int64(queryInt(t, f.pool, "SELECT id FROM campaigns"))
				m := takeOne(t, q)
				results := func() { finish(t, q, m, result) }
				stops := func() { stopped(t, f.store, id) }
				one, two := results, stops
				event := "UPDATE ON attempts"
				if !resultFirst {
					one, two, event = stops, results, "INSERT ON campaign_stops"
				}
				release := holdCommit(t, f.pool, event)
				first := beside(t, f.pool, 1, one)
				second := beside(t, f.pool, 2, two)
				release()
				<-first
				<-second
				state := "sending"
				if result.State != "" {
					state = string(result.State)
				}
				if got, want := byState(t, f.pool), "cancelled 3, "+state+" 1"; got != want {
					t.Errorf("%s, want %s", got, want)
				}
			})
		}
	}
}

// Row 20: a stop is added by the app, read by the worker, and stays. Cancelled
// is the end of a message.
func TestAStopCannotBeUndone(t *testing.T) {
	t.Parallel()
	f, id := approved(t)
	other := readyCampaign(t, f.store, "another brief", segment.Everyone()).ID
	app, worker := asApp(t, f.pool), asWorker(t, f.pool)
	const add = "INSERT INTO campaign_stops (campaign_id, stopped_at) VALUES ($1, now())"
	for who, pool := range map[string]*pgxpool.Pool{"the app": app, "the owner": f.pool, "the worker": worker} {
		if err := try(t, pool, add, other); err == nil {
			t.Errorf("%s stopped a campaign that is not approved", who)
		}
	}
	if err := try(t, worker, add, id); err == nil {
		t.Error("the worker added a stop")
	}
	if _, err := app.Exec(context.Background(), add, id); err != nil {
		t.Errorf("the app cannot add a stop: %v", err)
		exec(t, f.pool, fmt.Sprintf("INSERT INTO campaign_stops (campaign_id, stopped_at) VALUES (%d, now())", id))
	}
	for who, pool := range map[string]*pgxpool.Pool{"the app": app, "the worker": worker} {
		if err := try(t, pool, "SELECT campaign_id, stopped_at FROM campaign_stops"); err != nil {
			t.Errorf("%s cannot read the stops: %v", who, err)
		}
	}
	for _, statement := range []string{
		"UPDATE campaign_stops SET stopped_at = now()",
		fmt.Sprintf("UPDATE campaign_stops SET campaign_id = %d", other),
		"DELETE FROM campaign_stops",
		"TRUNCATE campaign_stops",
		"TRUNCATE campaigns CASCADE",
	} {
		for who, pool := range map[string]*pgxpool.Pool{"the app": app, "the worker": worker, "the owner": f.pool} {
			if err := try(t, pool, statement); err == nil {
				t.Errorf("%s: %s is let through", who, statement)
			}
		}
	}

	// Every arrow from and to "cancelled", on messages no stop has touched.
	f, _ = approved(t)
	const set = "UPDATE messages SET state = $1 WHERE person_id = 3"
	for _, from := range []string{"queued", "sending", "sent", "failed", "skipped", "uncertain", "cancelled"} {
		for _, to := range []string{"queued", "sending", "sent", "failed", "skipped", "uncertain", "cancelled"} {
			if from != "cancelled" && to != "cancelled" || from == to {
				continue
			}
			tx, err := f.pool.Begin(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(context.Background())
			path := []string{}
			switch from {
			case "cancelled", "sending":
				path = []string{from}
			case "sent", "failed", "skipped", "uncertain":
				path = []string{"sending", from}
			}
			reached := true
			for _, step := range path {
				if _, err := tx.Exec(context.Background(), set, step); err != nil {
					t.Errorf("bring a message to %s: %v", from, err)
					reached = false
					break
				}
			}
			if reached {
				_, err = tx.Exec(context.Background(), set, to)
				allowed := to == "cancelled" && (from == "queued" || from == "sending")
				if allowed != (err == nil) {
					t.Errorf("%s to %s: %v, want allowed %t", from, to, err, allowed)
				}
			}
			tx.Rollback(context.Background())
		}
	}
}
