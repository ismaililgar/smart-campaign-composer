package db_test

// A message that waits for its next try.

import (
	"context"
	"testing"
	"time"

	"campaign-composer/internal/db"
)

// moveClock sets the time that stands still of clockedQueue.
func moveClock(t *testing.T, f fixture, at time.Time) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), "UPDATE moved.clock SET at = $1", at); err != nil {
		t.Fatal(err)
	}
}

// triedAgainAfter is a queue on a clock that stands still at start, with one SMS
// whose first attempt ended with that wait.
func triedAgainAfter(t *testing.T, wait time.Duration) (f fixture, q *db.Queue, start time.Time) {
	t.Helper()
	f, _ = queued(t, 1)
	q = clockedQueue(t, f.pool, "at")
	start = time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	m := takeOne(t, q)
	if !finish(t, q, m, db.Result{Outcome: "unknown", Reason: "no answer", SentAgo: time.Millisecond, Wait: wait}) {
		t.Fatal("not written")
	}
	var after float64
	err := f.pool.QueryRow(context.Background(), "SELECT extract(epoch FROM next_at - $2)::float8 FROM messages WHERE id = $1",
		m.ID, start).Scan(&after)
	if err != nil || after != wait.Seconds() {
		t.Fatalf("the next try is %.3f s after the result, want %s (%v)", after, wait, err)
	}
	return f, q, start
}

// Row 3: not before its time.
func TestAWaitingMessageIsTakenAtItsTimeAndNotBefore(t *testing.T) {
	t.Parallel()
	for _, wait := range []time.Duration{time.Second, 5 * time.Minute} {
		t.Run(wait.String(), func(t *testing.T) {
			t.Parallel()
			f, q, start := triedAgainAfter(t, wait)
			for _, after := range []time.Duration{0, wait / 2, wait - time.Millisecond} {
				moveClock(t, f, start.Add(after))
				if got := take(t, q, "sms", 10); len(got) != 0 {
					t.Fatalf("taken %s after the result, the wait is %s", after, wait)
				}
			}
			moveClock(t, f, start.Add(wait+time.Millisecond))
			if got := take(t, q, "sms", 10); len(got) != 1 || got[0].Attempt != 2 {
				t.Errorf("after the wait of %s took %+v, want the second attempt", wait, got)
			}
		})
	}
}

// Row 3 and path 14: the clock of the database jumps while a message waits.
func TestAWaitingMessageWhenTheClockOfTheDatabaseJumps(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		wait, jump time.Duration
		due        bool
	}{
		"1 s, an hour forward":   {time.Second, time.Hour, true},
		"1 s, an hour back":      {time.Second, -time.Hour, true},
		"5 min, an hour forward": {5 * time.Minute, time.Hour, true},
		"5 min, an hour back":    {5 * time.Minute, -time.Hour, true},
		// A wait ends at most 300.5 s ahead; further comes from a clock set back.
		"5 min, 400 ms back": {5 * time.Minute, -400 * time.Millisecond, false},
		"5 min, 600 ms back": {5 * time.Minute, -600 * time.Millisecond, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q, start := triedAgainAfter(t, c.wait)
			if got := take(t, q, "sms", 10); len(got) != 0 {
				t.Fatalf("taken at once, the wait is %s", c.wait)
			}
			moveClock(t, f, start.Add(c.jump))
			if got := take(t, q, "sms", 10); len(got) == 1 != c.due {
				t.Errorf("took %d messages after the jump, due: %t", len(got), c.due)
			}
		})
	}
}

// Row 3: once taken again the message is leased, not waiting: a clock set back
// does not keep it for as long as a wait may be.
func TestALeaseAfterAWaitIsALeaseAgain(t *testing.T) {
	t.Parallel()
	f, q, start := triedAgainAfter(t, 5*time.Minute)
	moveClock(t, f, start.Add(5*time.Minute+time.Millisecond))
	if m := takeOne(t, q); m.Attempt != 2 {
		t.Fatalf("attempt %d, want 2", m.Attempt)
	}
	if got := take(t, q, "sms", 10); len(got) != 0 {
		t.Fatalf("taken while leased: %+v", got)
	}
	moveClock(t, f, start.Add(5*time.Minute-2*time.Second))
	if got := take(t, q, "sms", 10); len(got) != 1 {
		t.Errorf("a lease 62 s ahead: took %d messages, want it taken", len(got))
	}
}
