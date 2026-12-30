package db_test

// The steady clock. The clock of the database is moved by a function of its own
// name that only the connections with the schema moved in their path find.

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
)

// movable gives the database of pool a clock that can be moved.
func movable(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	exec(t, pool, `CREATE SCHEMA moved;
		CREATE TABLE moved.ahead (by interval);
		INSERT INTO moved.ahead VALUES ('0');
		CREATE FUNCTION moved.clock_timestamp() RETURNS timestamptz LANGUAGE sql VOLATILE
			AS 'SELECT pg_catalog.clock_timestamp() + (SELECT by FROM moved.ahead)';
		CREATE FUNCTION moved.now() RETURNS timestamptz LANGUAGE sql STABLE
			AS 'SELECT pg_catalog.now() + (SELECT by FROM moved.ahead)';
		GRANT USAGE ON SCHEMA moved TO PUBLIC;
		GRANT SELECT ON moved.ahead TO PUBLIC`)
}

// as returns a pool of its own on the database of pool, with these settings of
// its connections.
func as(t *testing.T, pool *pgxpool.Pool, settings map[string]string) *pgxpool.Pool {
	t.Helper()
	config := pool.Config()
	for name, value := range settings {
		config.ConnConfig.RuntimeParams[name] = value
	}
	own, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(own.Close)
	return own
}

// keep runs KeepTime until stop, which says how long it took to return.
func keep(t *testing.T, pool *pgxpool.Pool) (stop func() time.Duration, ended <-chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		db.KeepTime(ctx, pool)
	}()
	stop = func() time.Duration {
		start := time.Now()
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("KeepTime did not return")
		}
		return time.Since(start)
	}
	t.Cleanup(func() { stop() })
	return stop, done
}

// clockRow is the row of the clock; both are nil until it was first moved.
func clockRow(t *testing.T, pool *pgxpool.Pool) (at, seen *time.Time) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), "SELECT at, seen_at FROM steady_clock").Scan(&at, &seen); err != nil {
		t.Fatalf("read the clock: %v", err)
	}
	return at, seen
}

// clockRead is the steady clock and the clock of the database itself.
func clockRead(t *testing.T, pool *pgxpool.Pool) (steady, real time.Time) {
	t.Helper()
	err := pool.QueryRow(context.Background(), "SELECT steady_now(), pg_catalog.clock_timestamp()").Scan(&steady, &real)
	if err != nil {
		t.Fatalf("read the clock: %v", err)
	}
	return steady, real
}

// watch looks at the row for that long, counts how often it was moved and fails
// if at went back.
func watch(t *testing.T, pool *pgxpool.Pool, long time.Duration) (moves int) {
	t.Helper()
	last, _ := clockRow(t, pool)
	for end := time.Now().Add(long); time.Now().Before(end); {
		time.Sleep(50 * time.Millisecond)
		at, _ := clockRow(t, pool)
		if last != nil && (at == nil || at.Before(*last)) {
			t.Errorf("at went back from %v to %v", last, at)
		} else if at != nil && (last == nil || !at.Equal(*last)) {
			moves++
		}
		last = at
	}
	return moves
}

// beating wants the row moved twice within the time.
func beating(t *testing.T, pool *pgxpool.Pool, within time.Duration) {
	t.Helper()
	moves := 0
	for end := time.Now().Add(within); moves < 2; {
		if time.Now().After(end) {
			t.Fatalf("the row was moved %d times in %s, want it moved again and again", moves, within)
		}
		moves += watch(t, pool, 100*time.Millisecond)
	}
}

func TestTheSteadyClockKeepsItsPaceThroughJumps(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		keepers int
		jumps   []string
	}{
		"no jump":             {1, nil},
		"no jump, 5 keepers":  {5, nil},
		"2 s forward":         {1, []string{"2 seconds"}},
		"2 s back":            {1, []string{"-2 seconds"}},
		"2 min forward":       {1, []string{"2 minutes"}},
		"2 min back":          {1, []string{"-2 minutes"}},
		"1 h forward":         {1, []string{"1 hour"}},
		"1 h back":            {1, []string{"-1 hour"}},
		"1 h forward, 5 keep": {5, []string{"1 hour"}},
		"several in a row":    {2, []string{"1 hour", "-2 seconds", "2 minutes", "-1 hour", "2 seconds", "1 hour"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool, _ := campaigns(t)
			movable(t, pool)
			clock := as(t, pool, map[string]string{"search_path": "moved, pg_catalog, public"})
			for range c.keepers {
				keep(t, as(t, clock, map[string]string{"role": "campaign_worker"}))
			}
			time.Sleep(time.Second)
			steady, real := clockRead(t, clock)
			moves := 0
			for _, jump := range c.jumps {
				exec(t, pool, "UPDATE moved.ahead SET by = by + interval '"+jump+"'")
				if len(c.jumps) > 1 {
					moves += watch(t, clock, 500*time.Millisecond)
				}
			}
			_, now := clockRead(t, clock)
			moves += watch(t, clock, 3*time.Second-now.Sub(real))
			steadyAfter, realAfter := clockRead(t, clock)

			advanced, passed := steadyAfter.Sub(steady), realAfter.Sub(real)
			low, high := passed-300*time.Millisecond, passed+300*time.Millisecond
			if n := time.Duration(len(c.jumps)); n > 0 {
				low, high = passed-100*time.Millisecond-n*400*time.Millisecond, passed+100*time.Millisecond+n*time.Second
			}
			if advanced < low || advanced > high {
				t.Errorf("the steady clock advanced %s while %s passed, want %s to %s", advanced, passed, low, high)
			}
			if moves < 5 {
				t.Errorf("the row was moved %d times in 3 s, want about one in 0.3 s", moves)
			}
		})
	}
}

// Every process was away, or the database clock was set back while it was.
func TestTheFirstKeeperAfterAllWereAway(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		keepers int
		row     string // how far the row is from the clock of the database
	}{
		"a day, one starts":       {1, "-1 day"},
		"a day, two start":        {2, "-1 day"},
		"the clock is a day back": {1, "1 day"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool, _ := campaigns(t)
			exec(t, pool, "UPDATE steady_clock SET at = now() + interval '"+c.row+"', seen_at = now() + interval '"+c.row+"'")
			before, _ := clockRow(t, pool)
			for range c.keepers {
				keep(t, asWorker(t, pool))
			}
			watch(t, pool, 3*time.Second)
			at, _ := clockRow(t, pool)
			if c.row == "1 day" {
				if moved := at.Sub(*before); moved < 500*time.Millisecond || moved > 3500*time.Millisecond {
					t.Errorf("at moved %s in 3 s, want it to go on from where it was", moved)
				}
				return
			}
			for _, when := range []string{"after 3 s", "1.5 s later"} {
				at, _ := clockRow(t, pool)
				steady, real := clockRead(t, pool)
				if off := steady.Sub(real); off.Abs() > 300*time.Millisecond || real.Sub(*at).Abs() > time.Second {
					t.Errorf("%s: steady_now() is %s off and the row %s behind, want the whole gap added once", when, off, real.Sub(*at))
				}
				watch(t, pool, 1500*time.Millisecond)
			}
		})
	}
}

// A keeper that joins one that is keeping time does not take over the gap.
func TestAKeeperBesideAnotherDoesNotCatchUp(t *testing.T) {
	t.Parallel()
	pool, _ := campaigns(t)
	movable(t, pool)
	clock := as(t, pool, map[string]string{"search_path": "moved, pg_catalog, public"})
	keep(t, clock)
	beating(t, clock, 4*time.Second)
	exec(t, pool, "UPDATE moved.ahead SET by = interval '1 hour'")
	time.Sleep(time.Second)
	keep(t, as(t, clock, nil))
	watch(t, clock, 3*time.Second)

	var behind float64
	err := clock.QueryRow(context.Background(),
		"SELECT extract(epoch FROM clock_timestamp() - steady_now())::float8").Scan(&behind)
	if err != nil {
		t.Fatal(err)
	}
	if behind < 3598 || behind > 3600.5 {
		t.Errorf("the steady clock is %.1f s behind the database clock, want the hour to stay", behind)
	}
}

// A jump that was swallowed does not come back when all processes start again:
// only the time they were away is added.
func TestASwallowedJumpDoesNotComeBackAfterARestart(t *testing.T) {
	t.Parallel()
	pool, _ := campaigns(t)
	exec(t, pool, "UPDATE steady_clock SET at = now() - interval '25 hours', seen_at = now() - interval '1 day'")
	keep(t, asWorker(t, pool))
	watch(t, pool, 3*time.Second)
	steady, real := clockRead(t, pool)
	if off := real.Sub(steady) - time.Hour; off.Abs() > 300*time.Millisecond {
		t.Errorf("the steady clock is %s behind, want the hour of before", real.Sub(steady))
	}
}

func TestTheSteadyClockStartsAtTheTimeOfTheDatabase(t *testing.T) {
	t.Parallel()
	for name, role := range map[string]string{"worker": "campaign_worker", "app": "campaign_app"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool, _ := campaigns(t)
			if at, seen := clockRow(t, pool); at != nil || seen != nil {
				t.Fatalf("a new database has at %v and seen_at %v, want both null", at, seen)
			}
			keep(t, as(t, pool, map[string]string{"role": role}))
			for end := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) {
				at, _ := clockRow(t, pool)
				steady, real := clockRead(t, pool)
				if off := steady.Sub(real); off.Abs() > 300*time.Millisecond {
					t.Fatalf("steady_now() is %s off", off)
				}
				if at != nil {
					if behind := real.Sub(*at); behind.Abs() > time.Second {
						t.Errorf("the first beat left the row %s behind", behind)
					}
					return
				}
				if time.Now().After(end) {
					t.Fatal("the row was never moved")
				}
			}
		})
	}
}

func TestKeepTimeGoesOnAfterErrorsOfTheDatabase(t *testing.T) {
	t.Parallel()
	for name, fault := range map[string]string{"connections cut": "cut", "the row locked": "lock", "no table yet": "table"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			pool := dbtest.New(t)
			migrate := func() {
				if err := db.Migrate(ctx, pool); err != nil {
					t.Fatalf("migrate: %v", err)
				}
			}
			if fault != "table" {
				migrate()
			}
			_, ended := keep(t, as(t, pool, map[string]string{"application_name": "keeper"}))
			switch fault {
			case "table": // a worker may start before the api has migrated
				time.Sleep(time.Second)
				migrate()
			case "cut":
				beating(t, pool, 4*time.Second)
				for range 5 {
					exec(t, pool, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity
						WHERE datname = current_database() AND application_name = 'keeper'`)
					time.Sleep(200 * time.Millisecond)
				}
			case "lock":
				beating(t, pool, 4*time.Second)
				tx, err := pool.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				defer tx.Rollback(ctx)
				if _, err := tx.Exec(ctx, "SELECT FROM steady_clock FOR UPDATE"); err != nil {
					t.Fatal(err)
				}
				time.Sleep(3 * time.Second)
				if err := tx.Rollback(ctx); err != nil {
					t.Fatal(err)
				}
			}
			beating(t, pool, 4*time.Second)
			select {
			case <-ended:
				t.Error("KeepTime returned before its context ended")
			default:
			}
		})
	}
}

// A keeper that is slow to commit: whoever waited for the row counts from the
// time the slow one left in it, not from before the wait.
func TestAWaitForTheRowIsNotCountedTwice(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool, _ := campaigns(t)
	keep(t, asWorker(t, pool))
	beating(t, pool, 4*time.Second)
	for range 4 {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "SELECT FROM steady_clock FOR UPDATE"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(800 * time.Millisecond) // the keeper waits by now
		if _, err := tx.Exec(ctx, `UPDATE steady_clock SET at = at + (n - seen_at), seen_at = n
			FROM (SELECT clock_timestamp() AS n) c`); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		watch(t, pool, 400*time.Millisecond)
	}
	steady, real := clockRead(t, pool)
	if off := steady.Sub(real); off.Abs() > 300*time.Millisecond {
		t.Errorf("the steady clock is %s ahead after 4 waits", off)
	}
}

// Between two beats the clock goes on by itself, by a second at most.
func TestSteadyNowGoesOnFromTheLastBeat(t *testing.T) {
	t.Parallel()
	pool, _ := campaigns(t)
	for _, c := range []struct{ since, low, high string }{
		{"400 milliseconds", "0.4", "0.9"},
		{"5 seconds", "1", "1"},
		{"1 hour", "1", "1"}, // the clock of the database was set forward
		{"-1 hour", "0", "0"},
	} {
		exec(t, pool, "UPDATE steady_clock SET at = '2030-01-01', seen_at = clock_timestamp() - interval '"+c.since+"'")
		if queryInt(t, pool, "SELECT count(*) FROM steady_clock WHERE extract(epoch FROM steady_now() - at) BETWEEN "+c.low+" AND "+c.high) != 1 {
			t.Errorf("%s after the last beat: want steady_now() %s to %s s after it", c.since, c.low, c.high)
		}
	}
}

// What a starting keeper finds is old, but another one moves the row while it
// watches: it was not alone, and adds nothing of the hour.
func TestAStartingKeeperThatIsNotAloneAddsNoGap(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ found, other, ahead string }{
		// The clock jumped, and the living keeper has not beaten since.
		"the clock jumped before": {"1 hour", "UPDATE steady_clock SET at = at + interval '1 second', seen_at = clock_timestamp()", "0"},
		// It has beaten, and the clock jumps right after.
		"the clock jumps after": {"2 seconds", "UPDATE steady_clock SET at = clock_timestamp(), seen_at = clock_timestamp()", "1 hour"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool, _ := campaigns(t)
			movable(t, pool)
			clock := as(t, pool, map[string]string{"search_path": "moved, pg_catalog, public"})
			exec(t, clock, "UPDATE steady_clock SET at = clock_timestamp() - interval '"+c.found+"', seen_at = clock_timestamp() - interval '"+c.found+"'")
			keep(t, as(t, clock, nil))
			time.Sleep(700 * time.Millisecond)
			exec(t, clock, c.other)
			exec(t, pool, "UPDATE moved.ahead SET by = '"+c.ahead+"'")
			time.Sleep(2500 * time.Millisecond)
			if behind := queryInt(t, clock, "SELECT extract(epoch FROM clock_timestamp() - steady_now())::int"); behind < 3596 || behind > 3601 {
				t.Errorf("the steady clock is %d s behind the clock of the database, want the hour to stay", behind)
			}
		})
	}
}

// The first look fails: the time away is added all the same.
func TestAKeeperThatCannotLookAtItsStartLooksAgain(t *testing.T) {
	t.Parallel()
	pool, _ := campaigns(t)
	exec(t, pool, `UPDATE steady_clock SET at = now() - interval '1 day', seen_at = now() - interval '1 day';
		ALTER TABLE steady_clock RENAME TO away`)
	keep(t, pool)
	time.Sleep(time.Second)
	exec(t, pool, "ALTER TABLE away RENAME TO steady_clock")
	time.Sleep(3 * time.Second)
	steady, real := clockRead(t, pool)
	if off := steady.Sub(real); off.Abs() > 300*time.Millisecond {
		t.Errorf("the steady clock is %s off, want the day added", off)
	}
}

func TestKeepTimeReturnsSoonWhenItsContextEnds(t *testing.T) {
	t.Parallel()
	for name, moment := range map[string]string{"while it watches": "watch", "while the row is locked": "lock"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool, _ := campaigns(t)
			if moment == "watch" {
				exec(t, pool, "UPDATE steady_clock SET at = now() - interval '1 day', seen_at = now() - interval '1 day'")
			}
			stop, _ := keep(t, asWorker(t, pool))
			if moment == "lock" {
				beating(t, pool, 4*time.Second)
				tx, err := pool.Begin(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { tx.Rollback(context.Background()) })
				if _, err := tx.Exec(context.Background(), "SELECT FROM steady_clock FOR UPDATE"); err != nil {
					t.Fatal(err)
				}
			}
			time.Sleep(700 * time.Millisecond)
			if took := stop(); took > 2*time.Second {
				t.Errorf("KeepTime returned %s after its context ended", took)
			}
		})
	}
}

// Row 19.
func TestBothRolesMayOnlyMoveTheSteadyClock(t *testing.T) {
	t.Parallel()
	pool, _ := campaigns(t)
	for role, own := range map[string]*pgxpool.Pool{"campaign_app": asApp(t, pool), "campaign_worker": asWorker(t, pool)} {
		for _, statement := range []string{
			"SELECT one, at, seen_at FROM steady_clock",
			"SELECT steady_now()",
			"UPDATE steady_clock SET at = now(), seen_at = now()",
		} {
			if err := try(t, own, statement); err != nil {
				t.Errorf("%s, %s: %v, want it allowed", role, statement, err)
			}
		}
		for _, statement := range []string{
			"UPDATE steady_clock SET one = true",
			"INSERT INTO steady_clock DEFAULT VALUES",
			"DELETE FROM steady_clock",
			"TRUNCATE steady_clock",
		} {
			var refused *pgconn.PgError
			if err := try(t, own, statement); !errors.As(err, &refused) || refused.Code != "42501" {
				t.Errorf("%s, %s: %v, want it refused", role, statement, err)
			}
		}
		var column string
		var changes []string
		forEachRow(t, pool, `SELECT a.attname::text FROM pg_attribute a
			WHERE a.attrelid = 'steady_clock'::regclass AND a.attnum > 0 AND NOT a.attisdropped
				AND has_column_privilege('`+role+`', a.attrelid, a.attnum, 'UPDATE')
			ORDER BY 1`, []any{&column}, func() { changes = append(changes, column) })
		if want := []string{"at", "seen_at"}; !slices.Equal(changes, want) {
			t.Errorf("%s may change %v, want %v", role, changes, want)
		}
	}
	for _, statement := range []string{
		"INSERT INTO steady_clock DEFAULT VALUES",
		"INSERT INTO steady_clock (one) VALUES (false)",
	} {
		if err := try(t, pool, statement); err == nil {
			t.Errorf("%s: a second row", statement)
		}
	}
}
