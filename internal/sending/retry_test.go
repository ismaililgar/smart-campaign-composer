package sending_test

// A send that failed for the moment is tried again after a growing wait.

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"campaign-composer/internal/db"
	"campaign-composer/internal/sending"
)

// noRecord gives the messages to post and answers what a retry may ask before
// it sends: the provider is ready and has no record.
func noRecord(post http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/readyz":
			reply(200, `{"status":"ok"}`)(w, r)
		case r.Method == "GET":
			reply(404, `{"error":"no record of the key"}`)(w, r)
		default:
			post.ServeHTTP(w, r)
		}
	})
}

// failedBefore gives every message n earlier attempts that got no answer, ten
// minutes ago, and makes it due.
func (w world) failedBefore(n int) {
	w.t.Helper()
	if n == 0 {
		return
	}
	w.exec("UPDATE messages SET state = 'sending'")
	w.exec("UPDATE messages SET attempt = $1, next_at = now()", n)
	w.exec(`INSERT INTO attempts (message_id, number, leased_at, sent_at, ended_at, outcome, reason)
		SELECT m.id, i, now() - interval '10 minutes', now() - interval '10 minutes',
			now() - interval '10 minutes', 'unknown', 'no answer'
		FROM messages m, generate_series(1, $1::int) i`, n)
}

// waits are, in seconds, from the end of the last attempt of each message that
// is not final to its next one; shortest first.
func (w world) waits() (least, most float64, n int) {
	w.t.Helper()
	err := w.owner.QueryRow(context.Background(), `
		SELECT coalesce(min(s), 0), coalesce(max(s), 0), count(*) FROM (
			SELECT extract(epoch FROM m.next_at - a.ended_at)::float8 AS s
			FROM messages m JOIN attempts a ON a.message_id = m.id AND a.number = m.attempt
			WHERE m.state = 'sending' AND a.ended_at IS NOT NULL) AS waits`).Scan(&least, &most, &n)
	if err != nil {
		w.t.Fatal(err)
	}
	return least, most, n
}

// ended is how many attempts after the first before have their end.
func (w world) ended(before int) int {
	w.t.Helper()
	n, err := strconv.Atoi(w.text("SELECT count(*) FROM attempts WHERE number > $1 AND ended_at IS NOT NULL", before))
	if err != nil {
		w.t.Fatal(err)
	}
	return n
}

// within checks the wait of one message against its bounds in seconds, with
// 50 ms for the two readings of the clock.
func (w world) within(low, high float64) {
	w.t.Helper()
	// The send can be an attempt after the one that asked: its end is awaited.
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline) &&
		w.text("SELECT count(*) FROM attempts WHERE ended_at IS NULL") != "0"; {
		time.Sleep(10 * time.Millisecond)
	}
	least, most, n := w.waits()
	if n != 1 || least < low-0.05 || most > high+0.05 {
		w.t.Errorf("%d messages wait, %.2f s; want 1 that waits %.0f to %.0f s", n, least, low, high)
	}
}

// Row 1: 2 s, doubled with every attempt without a result up to 200 s, and up to
// half of it more.
func TestTheWaitGrowsWithEveryFailedAttempt(t *testing.T) {
	t.Parallel()
	for before, low := range []float64{2, 4, 8, 16, 32, 64, 128, 200, 200, 200, 200, 200} {
		t.Run(fmt.Sprintf("time %d", before+1), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.failedBefore(before)
			d := open(t, noRecord(reply(503, `{"error":"try again"}`)))
			r := w.send(d.url)
			r.until("the request and its end", func() bool { return postCount(d) == 1 && w.ended(before) > 0 })
			w.within(low, 1.5*low)
		})
	}
}

// Row 1: every failure for the moment, the third time.
func TestEveryFailureForTheMomentHasTheGrowingWait(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]http.HandlerFunc{
		"500": reply(500, `{}`),
		"503": reply(503, `{}`),
		"a timeout": func(w http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, r.Body)
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		},
		"a cut connection":     func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
		"200 of another shape": reply(200, `{"status":"ok"}`),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.failedBefore(2)
			d := open(t, noRecord(answer))
			r := start(t, w.workerPool(8), d.url, sending.Options{Timeout: 500 * time.Millisecond})
			r.until("the request and its end", func() bool { return postCount(d) == 1 && w.ended(2) > 0 })
			w.within(8, 12)
		})
	}
	t.Run("no connection", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t, 1)
		w.campaign(1, 1, one)
		server := httptest.NewServer(accepted)
		server.Close()
		r := w.send(server.URL)
		r.until("its end", func() bool { return w.ended(0) > 0 })
		w.within(2, 3)
	})
}

// Row 1: random jitter. Messages that failed together do not all come back
// together.
func TestTheWaitsAreNotAllTheSame(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		before    int
		low, high float64
		apart     float64 // the longest and the shortest of 40 are at least this far apart
	}{
		"the first time": {0, 2, 3, 0.2},
		"at the longest": {10, 200, 300, 20},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 40)
			w.campaign(1, 40, one)
			w.failedBefore(c.before)
			d := open(t, noRecord(reply(503, `{}`)))
			r := w.send(d.url)
			r.until("40 failures", func() bool { return postCount(d) >= 40 && w.ended(c.before) >= 40 })
			least, most, n := w.waits()
			if n != 40 || least < c.low-0.05 || most > c.high+0.05 {
				t.Errorf("%d messages wait from %.2f to %.2f s; want 40, from %.0f to %.0f s", n, least, most, c.low, c.high)
			}
			if most-least < c.apart {
				t.Errorf("waits from %.3f to %.3f s: all about the same", least, most)
			}
		})
	}
}

// Row 1: the sender does not sit out a wait.
func TestOtherMessagesAreSentWhileOneWaits(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 30)
	w.campaign(1, 30, one)
	d := open(t, noRecord(first(reply(503, `{}`), accepted)))
	r := w.send(d.url)
	r.until("29 sent", func() bool { return w.states() == "sending 1, sent 29" })
	r.until("the failure written", func() bool { return w.text("SELECT count(*) FROM attempts WHERE ended_at IS NULL") == "0" })
	w.within(2, 3)
}

// Row 2: the time of the next try is in the database: another sender, after a
// restart or a killed worker, goes on at that time.
func TestAWaitingMessageIsTakenAtItsTimeByAnotherSender(t *testing.T) {
	t.Parallel()
	goesOn := func(t *testing.T, w world, d *door) {
		t.Helper()
		var wait float64
		var due time.Time
		err := w.owner.QueryRow(context.Background(), `SELECT extract(epoch FROM m.next_at - a.ended_at)::float8, m.next_at
			FROM messages m JOIN attempts a ON a.message_id = m.id AND a.number = 1`).Scan(&wait, &due)
		if err != nil {
			t.Fatal(err)
		}
		if wait > 3.05 {
			t.Fatalf("the message waits %.2f s, want at most 3 s", wait)
		}
		r := w.send(d.url)
		r.until("a second attempt with its end", func() bool { return w.ended(1) > 0 })
		var late float64
		err = w.owner.QueryRow(context.Background(), `SELECT extract(epoch FROM leased_at - $1::timestamptz)::float8
			FROM attempts WHERE number = 2`, due).Scan(&late)
		if err != nil {
			t.Fatal(err)
		}
		if late < 0 || late > 1.5 {
			t.Errorf("taken %.2f s after its time, want 0 to 1.5 s", late)
		}
		// If it was only asked about so far, two minutes pass.
		if w.states() != "sent 1" {
			w.exec("UPDATE attempts SET leased_at = leased_at - interval '2 minutes', sent_at = sent_at - interval '2 minutes'")
			w.exec("UPDATE messages SET next_at = now() WHERE state = 'sending'")
		}
		r.until("sent", func() bool { return w.states() == "sent 1" })
	}
	t.Run("restarted", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t, 1)
		w.campaign(1, 1, one)
		d := open(t, noRecord(first(reply(503, `{}`), accepted)))
		r := w.send(d.url)
		r.until("a failure", w.answered)
		r.stop()
		goesOn(t, w, d)
	})
	t.Run("killed", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t, 1)
		w.campaign(1, 1, one)
		q := db.NewQueue(w.workerPool(2)) // a worker that is gone after its result
		got, err := q.Take(context.Background(), one, 1)
		if err != nil || len(got) != 1 {
			t.Fatalf("take: %d, %v", len(got), err)
		}
		_, err = q.Finish(context.Background(), got[0], db.Result{Outcome: "unknown", Reason: "no answer",
			SentAgo: time.Millisecond, Wait: 2 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		goesOn(t, w, open(t, noRecord(accepted)))
	})
}
