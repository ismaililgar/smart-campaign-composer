package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
)

// The slow taker reads the clock and stands still while another one takes the
// message and commits.
func TestAMessageTakenWhileATakeIsRunningIsNotTakenAgain(t *testing.T) {
	t.Parallel()
	f, q := queued(t, 1)
	exec(t, f.pool, `CREATE SCHEMA moved;
		CREATE FUNCTION moved.steady_now() RETURNS timestamptz LANGUAGE plpgsql VOLATILE AS $$
			DECLARE t timestamptz := pg_catalog.clock_timestamp();
			BEGIN PERFORM pg_catalog.pg_sleep(3); RETURN t; END $$;
		GRANT USAGE ON SCHEMA moved TO campaign_worker`)
	slow := db.NewQueue(workerPool(t, f.pool, func(c *pgxpool.Config) {
		c.ConnConfig.RuntimeParams["search_path"] = "moved, pg_catalog, public"
		c.ConnConfig.RuntimeParams["statement_timeout"] = "30s"
	}))
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	var got []db.Leased
	var err error
	done := make(chan struct{})
	go func() {
		defer close(done)
		got, err = slow.Take(ctx, "sms", 1)
	}()
	if !eventually(10*time.Second, func() bool {
		return queryInt(t, f.pool, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event = 'PgSleep'`) == 1
	}) {
		t.Fatal("the slow take did not start")
	}
	time.Sleep(time.Second) // further on than the margin of a lease
	m := takeOne(t, q)
	<-done
	if err != nil {
		t.Fatalf("slow take: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("message %d was taken again, attempt %d", m.ID, got[0].Attempt)
	}
}

// The same, and the one that took the message failed to send it: it has just
// begun the longest wait there is.
func TestAMessageThatWaitsIsNotTakenByATakeThatWasRunning(t *testing.T) {
	t.Parallel()
	f, q := queued(t, 1)
	exec(t, f.pool, `CREATE SCHEMA moved;
		CREATE FUNCTION moved.steady_now() RETURNS timestamptz LANGUAGE plpgsql VOLATILE AS $$
			DECLARE t timestamptz := pg_catalog.clock_timestamp();
			BEGIN PERFORM pg_catalog.pg_sleep(3); RETURN t; END $$;
		GRANT USAGE ON SCHEMA moved TO campaign_worker`)
	slow := db.NewQueue(workerPool(t, f.pool, func(c *pgxpool.Config) {
		c.ConnConfig.RuntimeParams["search_path"] = "moved, pg_catalog, public"
		c.ConnConfig.RuntimeParams["statement_timeout"] = "30s"
	}))
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	var got []db.Leased
	var err error
	done := make(chan struct{})
	go func() {
		defer close(done)
		got, err = slow.Take(ctx, "sms", 1)
	}()
	if !eventually(10*time.Second, func() bool {
		return queryInt(t, f.pool, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event = 'PgSleep'`) == 1
	}) {
		t.Fatal("the slow take did not start")
	}
	time.Sleep(time.Second) // further on than the margin of a wait
	m := takeOne(t, q)
	failed := db.Result{Outcome: "unknown", Reason: "no answer", SentAgo: time.Millisecond, Wait: db.MaxWait}
	if !finish(t, q, m, failed) {
		t.Error("the result was not written")
	}
	<-done
	if err != nil {
		t.Fatalf("slow take: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("message %d was taken before its wait was over, attempt %d", m.ID, got[0].Attempt)
	}
}

// A place given back after an answer is not late, though its message is open.
func TestAPlaceGivenBackDoesNotCountAsLate(t *testing.T) {
	t.Parallel()
	f, q, m, _ := sendingTwo(t)
	var held []db.Slot
	for range 5 {
		held = append(held, grab(t, f.pool, q, "sms", m.ID))
	}
	for _, s := range held {
		free(t, q, "sms", s)
	}
	if !finish(t, q, m, db.Result{Outcome: "unavailable", Reason: "503", SentAgo: time.Millisecond, Wait: time.Minute}) {
		t.Fatal("the result was not written")
	}
	spaced(t, f.pool, q, "after 5 answers with 503", 0)
}

// While a channel waits, only what a stop closes without a request is taken.
func TestWhatIsTakenWhileTheChannelWaits(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		outcome string // of the attempt before
		stopped bool
		want    int
	}{
		"stopped, 429":            {"rate_limited", true, 1},
		"stopped, never sent":     {"not_sent", true, 1},
		"stopped, may be there":   {"unknown", true, 0},
		"not stopped, 429":        {"rate_limited", false, 0},
		"not stopped, never sent": {"not_sent", false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q := queued(t, 1)
			if !finish(t, q, takeOne(t, q), db.Result{Outcome: c.outcome}) {
				t.Fatal("the result was not written")
			}
			if c.stopped {
				stopped(t, f.store, int64(queryInt(t, f.pool, "SELECT id FROM campaigns")))
			}
			block(t, q, "sms", time.Hour)
			if got := take(t, q, "sms", 10); len(got) != c.want {
				t.Errorf("took %d messages during the wait, want %d", len(got), c.want)
			}
		})
	}
}

// watchTime runs TimeMoves; the returned channel is closed when it returns.
func watchTime(ctx context.Context, pool *pgxpool.Pool) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		db.TimeMoves(ctx, pool)
	}()
	return done
}

func TestTimeMovesReturnsOnlyOnceTheClockMoved(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]string{"never moved": "", "left a day ago": "now() - interval '1 day'"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool, _ := campaigns(t)
			if row != "" {
				exec(t, pool, "UPDATE steady_clock SET at = "+row+", seen_at = "+row)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			done := watchTime(ctx, asWorker(t, pool))
			select {
			case <-done:
				t.Fatal("returned though nobody moves the clock")
			case <-time.After(time.Second):
			}
			keep(t, asWorker(t, pool))
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("did not return though the clock moves")
			}
			if ctx.Err() != nil {
				t.Error("returned only with the end of its context")
			}
		})
	}
}

func TestTimeMovesReturnsWhenItsContextEnds(t *testing.T) {
	t.Parallel()
	pool, _ := campaigns(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := watchTime(ctx, asWorker(t, pool))
	select {
	case <-done:
		t.Fatal("returned before its context ended")
	case <-time.After(time.Second):
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("did not return after its context ended")
	}
}
