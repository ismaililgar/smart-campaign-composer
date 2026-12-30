package db_test

// The one time of a channel. The expected times are those the database gave.

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
)

const (
	// (1 s + 25 ms) / 89 while no place is late, in the microseconds of the database.
	interval = ((time.Second+25*time.Millisecond)/89 + time.Microsecond/2) / time.Microsecond * time.Microsecond
	ahead    = 25 * time.Millisecond
)

// workerPool is asWorker with what WorkerConfig asks of the server, and room for
// many at once.
func workerPool(t *testing.T, pool *pgxpool.Pool, change func(*pgxpool.Config)) *pgxpool.Pool {
	t.Helper()
	asked, err := db.WorkerConfig("postgres://campaign_worker:x@localhost/x")
	if err != nil {
		t.Fatal(err)
	}
	config := asWorker(t, pool).Config()
	for name, value := range asked.ConnConfig.RuntimeParams {
		config.ConnConfig.RuntimeParams[name] = value
	}
	config.MaxConns = 20
	if change != nil {
		change(config)
	}
	own, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(own.Close)
	return own
}

// clockedQueue is the queue of a worker whose clock_timestamp() and now() are
// expression, over the row of moved.clock: at, a time that stands still, and
// ahead, how far the running clock is moved.
func clockedQueue(t *testing.T, pool *pgxpool.Pool, expression string) *db.Queue {
	t.Helper()
	exec(t, pool, `CREATE SCHEMA moved;
		CREATE TABLE moved.clock (at timestamptz, ahead interval);
		INSERT INTO moved.clock VALUES ('2030-01-01 12:00+00', '0');
		CREATE FUNCTION moved.clock_timestamp() RETURNS timestamptz LANGUAGE sql VOLATILE
			AS 'SELECT `+expression+` FROM moved.clock';
		CREATE FUNCTION moved.now() RETURNS timestamptz LANGUAGE sql VOLATILE
			AS 'SELECT `+expression+` FROM moved.clock';
		GRANT USAGE ON SCHEMA moved TO campaign_worker;
		GRANT SELECT ON moved.clock TO campaign_worker`)
	return db.NewQueue(workerPool(t, pool, func(c *pgxpool.Config) {
		c.ConnConfig.RuntimeParams["search_path"] = "moved, pg_catalog, public"
	}))
}

func slot(t *testing.T, q *db.Queue, channel string) db.Slot {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := q.Slot(ctx, channel, 0)
	if err != nil {
		t.Fatalf("slot of %s: %v", channel, err)
	}
	return s
}

// free gives the place of s back, as after an answer: what is tested here is the
// time, and a channel has only 10 places.
func free(t *testing.T, q *db.Queue, channel string, s db.Slot) {
	t.Helper()
	if !s.Given {
		return
	}
	if err := q.Free(context.Background(), channel, s); err != nil {
		t.Errorf("free %s: %v", channel, err)
	}
}

func nextAt(t *testing.T, pool *pgxpool.Pool, channel string) time.Time {
	t.Helper()
	var at time.Time
	err := pool.QueryRow(context.Background(), "SELECT next_at FROM send_slots WHERE channel = $1", channel).Scan(&at)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func setNextAt(t *testing.T, pool *pgxpool.Pool, channel string, at time.Time) {
	t.Helper()
	_, err := pool.Exec(context.Background(), "UPDATE send_slots SET next_at = $2 WHERE channel = $1", channel, at)
	if err != nil {
		t.Fatal(err)
	}
}

func databaseNow(t *testing.T, pool *pgxpool.Pool) time.Time {
	t.Helper()
	var at time.Time
	if err := pool.QueryRow(context.Background(), "SELECT clock_timestamp()").Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}

// Rows 11 and 12, at the edges: the clock stands still.
func TestASlotIsGivenAtMost25MillisecondsAhead(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	q := clockedQueue(t, f.pool, "at")
	at := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)

	for name, c := range map[string]struct {
		next, after time.Duration // of the row, from the clock: before and after
		given       bool
		wait        time.Duration // the longest, and the shortest
		least       time.Duration
	}{
		"idle for an hour":          {-time.Hour, interval, true, 0, 0},
		"free now":                  {0, interval, true, 0, 0},
		"10 ms ahead":               {10 * time.Millisecond, 10*time.Millisecond + interval, true, 10 * time.Millisecond, 10 * time.Millisecond},
		"25 ms ahead":               {ahead, ahead + interval, true, ahead, ahead},
		"a microsecond more":        {ahead + time.Microsecond, ahead + time.Microsecond, false, ahead + time.Microsecond, ahead + time.Microsecond},
		"1 s ahead":                 {time.Second, time.Second, false, time.Second, time.Second},
		"more than 1 s: set back":   {time.Second + time.Microsecond, time.Second, false, time.Second + time.Microsecond, time.Microsecond},
		"an hour: set back by much": {time.Hour, time.Second, false, time.Second, time.Microsecond},
	} {
		setNextAt(t, f.pool, "sms", at.Add(c.next))
		s := slot(t, q, "sms")
		free(t, q, "sms", s)
		if s.Given != c.given || s.Wait > c.wait || s.Wait < c.least || s.Read.IsZero() {
			t.Errorf("%s: given %t, wait %s; want %t, %s to %s", name, s.Given, s.Wait, c.given, c.least, c.wait)
		}
		if got := nextAt(t, f.pool, "sms").Sub(at); got != c.after {
			t.Errorf("%s: the row is %s ahead, want %s", name, got, c.after)
		}
	}
}

// Row 12: after an idle hour, and when the clock goes forward by less and by
// more than a second, the times that passed are not handed out.
func TestNoBunchAfterAnIdleTimeOrAClockSetForward(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	q := clockedQueue(t, f.pool, "at")
	at := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	setNextAt(t, f.pool, "sms", at.Add(-time.Hour))

	for _, forward := range []time.Duration{0, 500 * time.Millisecond, time.Hour} {
		at = at.Add(forward)
		_, err := f.pool.Exec(context.Background(), "UPDATE moved.clock SET at = $1", at)
		if err != nil {
			t.Fatal(err)
		}
		// Three fit between now and 25 ms ahead: at 0, 11.5 and 23 ms.
		for i := range 3 {
			s := slot(t, q, "sms")
			free(t, q, "sms", s)
			if !s.Given || s.Wait != time.Duration(i)*interval {
				t.Errorf("clock forward %s, slot %d: given %t, wait %s", forward, i, s.Given, s.Wait)
			}
		}
		if s := slot(t, q, "sms"); s.Given {
			t.Errorf("clock forward %s: a fourth slot at once", forward)
		}
		if got := nextAt(t, f.pool, "sms").Sub(at); got != 3*interval {
			t.Errorf("clock forward %s: the row is %s ahead, want %s", forward, got, 3*interval)
		}
	}
}

// Row 12: the running clock is set back while a worker sends.
func TestSlotsGoOnSoonAfterTheClockIsSetBack(t *testing.T) {
	t.Parallel()
	for _, back := range []time.Duration{10 * time.Millisecond, 500 * time.Millisecond, 3 * time.Second, time.Hour} {
		t.Run(back.String(), func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			q := clockedQueue(t, f.pool, "pg_catalog.clock_timestamp() + ahead")
			var moved time.Duration // of the clock of the worker against the real one
			var given []time.Time   // the slots in real time
			give := func(n int) {
				t.Helper()
				for tries := 0; n > 0; tries++ {
					if tries > 1000 {
						t.Fatal("no more slots are given")
					}
					s := slot(t, q, "sms")
					free(t, q, "sms", s)
					if s.Wait > 1100*time.Millisecond {
						t.Fatalf("told to wait %s", s.Wait)
					}
					if s.Given {
						given = append(given, nextAt(t, f.pool, "sms").Add(-interval-moved))
						n--
					}
					time.Sleep(s.Wait)
				}
			}
			give(20)
			before := len(given)
			moved = -back
			exec(t, f.pool, fmt.Sprintf("UPDATE moved.clock SET ahead = '-%d milliseconds'", back.Milliseconds()))
			setBack := databaseNow(t, f.pool)
			give(20)

			// Sleeping and querying take longer on a loaded machine; a row left
			// ahead by the jump would take as long as the jump.
			if pause := given[before].Sub(setBack); pause > 2*time.Second {
				t.Errorf("the next slot came %s after the clock was set back", pause)
			}
			// 11.5 ms apart is at most 87 in any second.
			for i := 1; i < len(given); i++ {
				if apart := given[i].Sub(given[i-1]); apart < interval {
					t.Errorf("slots %d and %d are %s apart in real time", i-1, i, apart)
				}
			}
		})
	}
}

// Row 11: 50 takers at once. Each change of a row is logged by the database.
func TestSlotsOfManyTakersAreApartAndTheChannelsIndependent(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	exec(t, f.pool, `CREATE TABLE given (n bigserial, channel text, next_at timestamptz, at timestamptz);
		CREATE FUNCTION note_slot() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER AS $$
		BEGIN
			INSERT INTO given (channel, next_at, at) VALUES (NEW.channel, NEW.next_at, clock_timestamp());
			RETURN NULL;
		END $$;
		CREATE TRIGGER noted AFTER UPDATE ON send_slots FOR EACH ROW
			WHEN (NEW.next_at IS DISTINCT FROM OLD.next_at) EXECUTE FUNCTION note_slot()`)
	q := db.NewQueue(workerPool(t, f.pool, nil))

	var wg sync.WaitGroup
	var mu sync.Mutex
	count := map[string]int{}
	start := make(chan struct{})
	for i := range 50 {
		channel := []string{"sms", "email"}[i%2]
		wg.Go(func() {
			<-start
			deadline := time.Now().Add(20 * time.Second)
			for given := 0; given < 2; {
				s, err := q.Slot(context.Background(), channel, 0)
				if err != nil || time.Now().After(deadline) {
					t.Errorf("slot of %s: %v", channel, err)
					return
				}
				free(t, q, channel, s)
				if s.Given {
					given++
					mu.Lock()
					count[channel]++
					mu.Unlock()
				}
				time.Sleep(s.Wait)
			}
		})
	}
	close(start)
	wg.Wait()

	for _, channel := range []string{"sms", "email"} {
		var all, near, far int
		err := f.pool.QueryRow(context.Background(), `
			SELECT count(*),
				count(*) FILTER (WHERE next_at - before < $2::interval),
				count(*) FILTER (WHERE next_at - at > $3::interval)
			FROM (SELECT next_at, at, lag(next_at) OVER (ORDER BY n) AS before
				FROM given WHERE channel = $1) AS g`, channel, interval, ahead+interval).Scan(&all, &near, &far)
		if err != nil {
			t.Fatal(err)
		}
		if count[channel] != 50 || all != 50 || near != 0 || far != 0 {
			t.Errorf("%s: %d given, %d stored, %d closer than the interval, %d further than 25 ms ahead; want 50, 50, 0, 0",
				channel, count[channel], all, near, far)
		}
	}
}

// Row 11: a locked row of one channel does not hold up the other.
func TestALockedChannelDoesNotHoldUpTheOther(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	q := db.NewQueue(workerPool(t, f.pool, nil))
	held, err := f.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer held.Rollback(context.Background())
	if _, err := held.Exec(context.Background(), "SELECT FROM send_slots WHERE channel = 'sms' FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	if s := slot(t, q, "email"); !s.Given {
		t.Errorf("no email slot beside a held SMS row: %+v", s)
	}
}

// Row 12: the time is read after the lock, also when the holder gives up.
func TestAWaiterGetsATimeFromAfterItsWait(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	q := db.NewQueue(workerPool(t, f.pool, func(c *pgxpool.Config) {
		c.ConnConfig.RuntimeParams["application_name"] = "waiter"
	}))
	ctx := context.Background()
	held, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Rollback(ctx)
	if _, err := held.Exec(ctx, "SELECT FROM send_slots WHERE channel = 'sms' FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	got := make(chan db.Slot, 1)
	go func() {
		s, err := q.Slot(ctx, "sms", 0)
		if err != nil {
			t.Errorf("slot: %v", err)
		}
		got <- s
	}()
	for deadline := time.Now().Add(5 * time.Second); queryInt(t, f.pool, `SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND application_name = 'waiter' AND wait_event_type = 'Lock'`) == 0; {
		if len(got) != 0 || time.Now().After(deadline) {
			t.Fatal("the taker did not wait for the row")
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	released, releasedHere := databaseNow(t, f.pool), time.Now()
	if err := held.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	s := <-got
	if !s.Given || s.Read.Before(releasedHere) {
		t.Errorf("given %t, read %s before the row was free", s.Given, releasedHere.Sub(s.Read))
	}
	if slotAt := nextAt(t, f.pool, "sms").Add(-interval); slotAt.Before(released) {
		t.Errorf("the slot is %s older than the release of the row", released.Sub(slotAt))
	}
}

// mutedProxy stops passing what the worker sends at its n-th write, and keeps
// the connection to the database open: a holder that goes silent or dies unseen.
type mutedProxy struct {
	mu    sync.Mutex
	left  int
	muted chan struct{} // closed at the n-th write
}

func silenced(t *testing.T, pool *pgxpool.Pool, n int) (*mutedProxy, *db.Queue) {
	t.Helper()
	p := &mutedProxy{muted: make(chan struct{})}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var target string
	var mu sync.Mutex
	var conns []net.Conn
	own := workerPool(t, pool, func(c *pgxpool.Config) {
		target = net.JoinHostPort(c.ConnConfig.Host, strconv.Itoa(int(c.ConnConfig.Port)))
		c.ConnConfig.Host, c.ConnConfig.Port = "127.0.0.1", uint16(listener.Addr().(*net.TCPAddr).Port)
	})
	// Registered after the pool, so it runs first: the pool closes only then.
	t.Cleanup(func() {
		listener.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			c.Close()
		}
	})
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", target)
			if err != nil {
				client.Close()
				continue
			}
			mu.Lock()
			conns = append(conns, client, server)
			mu.Unlock()
			go func() {
				buffer := make([]byte, 64<<10)
				for {
					n, err := server.Read(buffer)
					client.Write(buffer[:n])
					if err != nil {
						client.Close()
						return
					}
				}
			}()
			go func() {
				buffer := make([]byte, 64<<10)
				silent := false
				for {
					n, err := client.Read(buffer)
					if err != nil {
						if !silent {
							server.Close()
						}
						return
					}
					p.mu.Lock()
					if p.left > 0 {
						if p.left--; p.left == 0 {
							silent = true
							close(p.muted)
						}
					}
					p.mu.Unlock()
					if !silent {
						server.Write(buffer[:n])
					}
				}
			}()
		}
	}()
	if err := own.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	p.left = n
	p.mu.Unlock()
	return p, db.NewQueue(own)
}

// Row 12: whatever a taker had sent when it went silent, the row is free again
// after about a second.
func TestASilentHolderDoesNotKeepTheRow(t *testing.T) {
	t.Parallel()
	for n := 1; n <= 12; n++ {
		hit := false
		t.Run(fmt.Sprintf("silent at write %d", n), func(t *testing.T) {
			f := newFixture(t)
			p, faulty := silenced(t, f.pool, n)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			done := make(chan struct{})
			go func() {
				defer close(done)
				faulty.Slot(ctx, "sms", 0)
			}()
			defer func() {
				cancel()
				<-done
			}()
			select {
			case <-p.muted:
				hit = true
			case <-done:
				return // fewer writes than n
			}
			time.Sleep(50 * time.Millisecond) // for the database to have what was sent
			began := time.Now()
			if s := slot(t, db.NewQueue(workerPool(t, f.pool, nil)), "sms"); !s.Given {
				t.Errorf("no slot: %+v", s)
			}
			if waited := time.Since(began); waited > 4*time.Second {
				t.Errorf("the row was held for %s", waited)
			}
		})
		if !hit {
			if n == 1 {
				t.Error("the taker sent nothing to the database")
			}
			return
		}
	}
}

// Rows 9 and 12: a cut connection loses a slot at worst, it never gives one that
// is not stored.
func TestACutWhileTakingASlotNeverGivesItTwice(t *testing.T) {
	t.Parallel()
	cutEverywhere(t, func(t *testing.T, n int, forward bool) bool {
		f := newFixture(t)
		c, faulty, gone := cutting(t, f.pool)
		c.arm(n, forward)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		before := databaseNow(t, f.pool)
		setNextAt(t, f.pool, "sms", before)
		s, err := faulty.Slot(ctx, "sms", 0)
		gone()

		advanced := nextAt(t, f.pool, "sms").Sub(before)
		switch {
		case err != nil && s.Given:
			t.Errorf("an error and a slot: %v", err)
		case err == nil && (!s.Given || advanced < interval):
			t.Errorf("given %t, the row moved %s", s.Given, advanced)
		}
		return c.wasHit()
	})
}

// Row 13: how late a slot is used is measured from before the database read its
// clock, so that a slow answer counts as being late. The clock here takes 300 ms.
func TestReadIsFromBeforeTheClockOfTheDatabaseWasRead(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	q := clockedQueue(t, f.pool,
		"pg_catalog.clock_timestamp() + ahead + (SELECT ''0''::interval FROM pg_catalog.pg_sleep(0.3))")
	began := time.Now()
	s := slot(t, q, "sms")
	if !s.Read.After(began) || time.Since(s.Read) < 300*time.Millisecond {
		t.Errorf("read %s after the call began and %s before it returned, want at least 300ms before",
			s.Read.Sub(began), time.Since(s.Read))
	}
}
