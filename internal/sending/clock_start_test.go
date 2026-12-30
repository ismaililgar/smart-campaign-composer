package sending_test

// After all processes were away the steady clock is behind until it has caught
// up. Nothing is taken, held or sent before that.

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/sending"
)

// away leaves the steady clock as after that long without a process.
func (w world) away(long string) {
	w.t.Helper()
	w.exec("UPDATE steady_clock SET at = clock_timestamp() - $1::text::interval, seen_at = clock_timestamp() - $1::text::interval", long)
}

// lockClockRow keeps the clock from being moved until release.
func (w world) lockClockRow() (release func()) {
	w.t.Helper()
	tx, err := w.owner.Begin(context.Background())
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { tx.Rollback(context.Background()) })
	if _, err := tx.Exec(context.Background(), "SELECT FROM steady_clock FOR UPDATE"); err != nil {
		w.t.Fatal(err)
	}
	return func() { tx.Rollback(context.Background()) }
}

// noteEarly records every lease, hold and slot written while the gap is missing.
func (w world) noteEarly() {
	w.t.Helper()
	w.exec(`CREATE TABLE early (what text)`)
	w.exec(`CREATE FUNCTION note_early() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER AS $$ BEGIN
		IF (SELECT clock_timestamp() - at > interval '1 minute' FROM public.steady_clock) THEN
			INSERT INTO public.early VALUES (TG_TABLE_NAME);
		END IF;
		RETURN NULL;
	END $$`)
	for _, on := range []string{"INSERT ON attempts", "UPDATE ON send_places", "UPDATE ON send_slots"} {
		w.exec("CREATE TRIGGER note_early AFTER " + on + " FOR EACH ROW EXECUTE FUNCTION note_early()")
	}
}

func TestNothingIsSentBeforeTheSteadyClockHasStarted(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		away   string
		locked bool // the row cannot be moved for 3 s
	}{
		"an hour, the row locked": {"1 hour", true},
		"a day":                   {"1 day", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 20)
			w.campaign(1, 20, one)
			// A place lost before the processes went away.
			w.exec("UPDATE send_places SET held_until = '2000-01-01', token = token + 1 WHERE channel = 'email' AND place = 1")
			w.away(c.away)
			w.noteEarly()
			var mu sync.Mutex
			var now, most, early int
			keys := map[string]int{}
			h, _ := mock(t, nil)
			d := open(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" {
					h.ServeHTTP(rw, r)
					return
				}
				key := string(peek(r))
				behind := w.text("SELECT clock_timestamp() - at > interval '1 minute' FROM steady_clock") == "true"
				mu.Lock()
				now++
				most = max(most, now)
				keys[key]++
				if behind {
					early++
				}
				mu.Unlock()
				time.Sleep(2 * time.Second)
				mu.Lock()
				now--
				mu.Unlock()
				h.ServeHTTP(rw, r)
			}))
			release := func() {}
			if c.locked {
				release = w.lockClockRow()
			}
			o := sending.Options{Timeout: 8 * time.Second}
			r := start(t, w.workerPool(8), d.url, o)
			start(t, w.workerPool(8), d.url, o)
			if c.locked {
				time.Sleep(3 * time.Second)
				if n := w.text("SELECT count(*) FROM attempts"); n != "0" || d.count() != 0 {
					t.Errorf("%s attempts and %d requests while the clock cannot start", n, d.count())
				}
				release()
			}
			r.until("all sent", func() bool { return w.states() == "sent 20" })
			if got := w.text("SELECT string_agg(DISTINCT what, ', ') FROM early"); got != "" {
				t.Errorf("written before the gap was added: %s", got)
			}
			mu.Lock()
			defer mu.Unlock()
			if early != 0 {
				t.Errorf("%d requests before the gap was added", early)
			}
			if most > 10 {
				t.Errorf("%d requests at once, want 10 at most", most)
			}
			for key, n := range keys {
				if n != 1 {
					t.Errorf("a key arrived %d times: %s", n, strings.TrimSpace(key))
				}
			}
			if got := w.text("SELECT count(*) FROM attempts"); got != "20" {
				t.Errorf("%s attempts, want 20: none was taken twice", got)
			}
		})
	}
}

// A living keeper moves the row: the start is not held up for 1.5 s.
func TestBesideALivingKeeperASenderStartsAtOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 1)
	w.campaign(1, 1, one)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		db.KeepTime(ctx, w.owner)
	}()
	t.Cleanup(func() { cancel(); <-done })
	time.Sleep(time.Second)
	d := open(t, accepted)
	began := time.Now()
	r := w.send(d.url)
	r.until("the request", func() bool { return d.count() == 1 })
	if after := time.Since(began); after > time.Second {
		t.Errorf("the first request after %s, want under 1 s", after)
	}
}

func TestAStopWhileTheSteadyClockHasNotStarted(t *testing.T) {
	t.Parallel()
	for name, unreachable := range map[string]bool{"the row cannot be moved": false, "no database": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.away("1 hour")
			d := open(t, accepted)
			pool := w.workerPool(4)
			if unreachable {
				config := pool.Config()
				config.ConnConfig.Host, config.ConnConfig.Port = "127.0.0.1", 1
				config.ConnConfig.Fallbacks = nil
				closed, err := pgxpool.NewWithConfig(context.Background(), config)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(closed.Close)
				pool = closed
			} else {
				w.lockClockRow()
			}
			r := start(t, pool, d.url, sending.Options{})
			time.Sleep(2500 * time.Millisecond)
			if n := d.count(); n != 0 {
				t.Errorf("%d requests while the clock has not started", n)
			}
			began := time.Now()
			r.stop()
			if after := time.Since(began); after > 5*time.Second {
				t.Errorf("Run returned %s after the stop", after)
			}
		})
	}
}
