package db_test

// A channel that was told to wait. The expected times are those of a clock that
// stands still until it is moved.

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
)

// blocking is a queue on a clock that stands still at start, and another one on
// the same clock, as of a second worker or one started later.
func blocking(t *testing.T) (f fixture, q, other *db.Queue, start time.Time) {
	t.Helper()
	f = newFixture(t)
	q = clockedQueue(t, f.pool, "at")
	other = db.NewQueue(workerPool(t, f.pool, func(c *pgxpool.Config) {
		c.ConnConfig.RuntimeParams["search_path"] = "moved, pg_catalog, public"
	}))
	return f, q, other, time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
}

func block(t *testing.T, q *db.Queue, channel string, wait time.Duration) {
	t.Helper()
	if err := q.Block(context.Background(), channel, wait); err != nil {
		t.Fatalf("block %s: %v", channel, err)
	}
}

// given says whether a slot of channel is given now, and frees its place.
func given(t *testing.T, q *db.Queue, channel string) bool {
	t.Helper()
	s := slot(t, q, channel)
	free(t, q, channel, s)
	return s.Given
}

// Row 5: no slot before the end, for any worker; the other channel goes on.
func TestNoSlotIsGivenWhileAChannelWaits(t *testing.T) {
	t.Parallel()
	f, q, other, start := blocking(t)
	block(t, q, "sms", 10*time.Second)
	for _, after := range []time.Duration{0, time.Second, 5 * time.Second, 10*time.Second - time.Millisecond} {
		moveClock(t, f, start.Add(after))
		for name, worker := range map[string]*db.Queue{"the same worker": q, "another or a restarted one": other} {
			if given(t, worker, "sms") {
				t.Errorf("%s: a slot %s into a wait of 10 s", name, after)
			}
		}
		if !given(t, other, "email") {
			t.Errorf("no email slot %s into the wait of SMS", after)
		}
	}
	if n := queryInt(t, f.pool, "SELECT count(*) FROM send_places WHERE held_until > '-infinity'"); n != 0 {
		t.Errorf("%d places are held though no slot was given", n)
	}
	moveClock(t, f, start.Add(10*time.Second+time.Millisecond))
	if !given(t, other, "sms") {
		t.Error("no slot after the wait")
	}
}

// Row 5: of two waits the one that ends later counts.
func TestTheLongerOfTwoWaitsCounts(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		later, second, end time.Duration // of the second 429, its wait, and when both are over
	}{
		"a shorter one":  {time.Second, 2 * time.Second, 10 * time.Second},
		"a longer one":   {time.Second, 20 * time.Second, 21 * time.Second},
		"as long, later": {5 * time.Second, 10 * time.Second, 15 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q, other, start := blocking(t)
			block(t, q, "sms", 10*time.Second)
			moveClock(t, f, start.Add(c.later))
			block(t, other, "sms", c.second)
			moveClock(t, f, start.Add(c.end-time.Millisecond))
			if given(t, q, "sms") {
				t.Errorf("a slot before %s", c.end)
			}
			moveClock(t, f, start.Add(c.end+time.Millisecond))
			if !given(t, q, "sms") {
				t.Errorf("no slot after %s", c.end)
			}
		})
	}
}

// Row 5 and path 5: after the wait the slots go on one by one.
func TestNoBunchAfterAWait(t *testing.T) {
	t.Parallel()
	f, q, _, start := blocking(t)
	setNextAt(t, f.pool, "sms", start)
	block(t, q, "sms", 10*time.Second)
	if given(t, q, "sms") {
		t.Fatal("a slot during the wait")
	}
	moveClock(t, f, start.Add(10*time.Second+time.Millisecond))
	// Three fit between now and 25 ms ahead: at 0, 11.5 and 23 ms.
	for i := range 3 {
		s := slot(t, q, "sms")
		free(t, q, "sms", s)
		if !s.Given || s.Wait != time.Duration(i)*interval {
			t.Errorf("slot %d after the wait: given %t, wait %s", i, s.Given, s.Wait)
		}
	}
	if given(t, q, "sms") {
		t.Error("a fourth slot at once")
	}
}

// Row 6: the clock of the database jumps during a wait: the channel goes on
// after at most one more wait.
func TestAWaitWhenTheClockOfTheDatabaseJumps(t *testing.T) {
	t.Parallel()
	const wait = 10 * time.Second
	for name, jump := range map[string]time.Duration{
		"an hour forward": time.Hour, "an hour back": -time.Hour, "3 s back": -3 * time.Second,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q, _, start := blocking(t)
			block(t, q, "sms", wait)
			if given(t, q, "sms") {
				t.Fatal("a slot during the wait")
			}
			now := start.Add(jump)
			moveClock(t, f, now)
			// After a jump forward the wait is over.
			if got := given(t, q, "sms"); jump > 0 {
				if !got {
					t.Error("no slot after the clock passed the end of the wait")
				}
				return
			}
			moveClock(t, f, now.Add(wait+time.Millisecond))
			if given(t, q, "sms") {
				return
			}
			// The next time of the channel, set back too, is pulled to 1 s ahead.
			moveClock(t, f, now.Add(wait+time.Second+2*time.Millisecond))
			if !given(t, q, "sms") {
				t.Errorf("no slot %s after the clock was set back", wait+time.Second)
			}
		})
	}
}

// Criterion 1: the message of a 429 does not wait itself, its channel does.
func TestAResultWithoutAWaitIsDueAtOnce(t *testing.T) {
	t.Parallel()
	_, q := queued(t, 1)
	m := takeOne(t, q)
	if !finish(t, q, m, db.Result{Outcome: "rate_limited", Reason: "429", SentAgo: time.Millisecond}) {
		t.Fatal("not written")
	}
	if got := take(t, q, "sms", 10); len(got) != 1 || got[0].Attempt != 2 {
		t.Errorf("took %+v at once, want the second attempt", got)
	}
}
