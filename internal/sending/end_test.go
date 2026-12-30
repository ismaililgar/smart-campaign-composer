package sending_test

// The end: one hour from the first request that left, and no retry after a 4xx.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/provider"
)

// attempt is an earlier one of a message. outcome "": the worker crashed, so
// nothing is known of it.
type attempt struct {
	outcome string
	ago     time.Duration // since it was leased
	left    time.Duration // since its request left; 0: none left
}

// unanswered is a request that left that long ago and got no answer.
func unanswered(ago time.Duration) attempt { return attempt{"unknown", ago, ago} }

// answeredAs is one that got that outcome when it left.
func answeredAs(outcome string, ago time.Duration) attempt { return attempt{outcome, ago, ago} }

// history gives the messages of the people matching where those earlier
// attempts, and makes them due.
func (w world) history(where string, attempts ...attempt) {
	w.t.Helper()
	w.exec("UPDATE messages SET state = 'sending' WHERE " + where)
	w.exec("UPDATE messages SET attempt = $1, next_at = now() WHERE "+where, len(attempts))
	for i, a := range attempts {
		var left any
		if a.left != 0 {
			left = a.left
		}
		w.exec(`INSERT INTO attempts (message_id, number, leased_at, sent_at, ended_at, outcome)
			SELECT id, $1::int, now() - $2::interval, now() - $3::interval,
				CASE WHEN $4 <> '' THEN now() - coalesce($3::interval, $2::interval) END, nullif($4, '')
			FROM messages WHERE `+where, i+1, a.ago, left, a.outcome)
	}
}

// isCancel says whether a path is that of the cancel of a key.
func isCancel(path string) bool {
	return strings.HasPrefix(path, "/messages/") && strings.HasSuffix(path, "/cancel")
}

// asked gives the cancels to cancel and the messages to post. The provider is
// always ready; it has nothing else.
func asked(cancel, post http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/readyz":
			reply(200, `{"status":"ok"}`)(w, r)
		case r.Method == "POST" && isCancel(r.URL.Path):
			cancel.ServeHTTP(w, r)
		case r.Method == "POST" && r.URL.Path == "/messages":
			post.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}

var saysCancelled = reply(200, `{"state":"cancelled"}`)

// idle says that no attempt is open.
func (w world) idle() bool {
	w.t.Helper()
	return w.text("SELECT count(*) FROM attempts WHERE ended_at IS NULL") == "0"
}

// age lets that much time pass for what is being sent, in the database: all
// that happened is older, and the next try is now. Only while idle.
func (w world) age(d time.Duration) {
	w.t.Helper()
	w.exec(`UPDATE attempts SET leased_at = leased_at - $1::interval, sent_at = sent_at - $1::interval,
		ended_at = ended_at - $1::interval`, d)
	w.exec("UPDATE messages SET next_at = now() WHERE state = 'sending'")
}

// ago is a time since a request left, as short as the test needs it.
const (
	minutes5  = 5 * time.Minute
	minutes10 = 10 * time.Minute
	minutes59 = 59 * time.Minute
	minutes61 = 61 * time.Minute
)

// Row 8 and path 16: the hour begins with the first request that left, a 429
// included. Nothing leaves after it.
func TestTheHourBeginsWithTheFirstRequestThatLeft(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		earlier []attempt
		sent    bool
	}{
		"left 59 min ago":               {[]attempt{unanswered(minutes59)}, true},
		"left 61 min ago":               {[]attempt{unanswered(minutes61)}, false},
		"the first of two counts, over": {[]attempt{unanswered(minutes61), answeredAs("unavailable", minutes5)}, false},
		"the first of two counts, not":  {[]attempt{unanswered(minutes59), unanswered(minutes5)}, true},
		"429 for 59 min":                {[]attempt{answeredAs("rate_limited", minutes59)}, true},
		"429 for 61 min":                {[]attempt{answeredAs("rate_limited", minutes61), answeredAs("rate_limited", time.Minute)}, false},
		"crashed 61 min ago":            {[]attempt{{"", minutes61, 0}}, false},
		"leased 61 min ago, left 59":    {[]attempt{{"unknown", minutes61, minutes59}}, true},
		"leased 61 min ago, never left": {[]attempt{{"not_sent", minutes61, 0}}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", c.earlier...)
			d := open(t, asked(saysCancelled, accepted))
			r := w.send(d.url)
			r.until("a final state", func() bool { return w.states() != "sending 1" })
			want, posts := "failed 1", 0
			if c.sent {
				want, posts = "sent 1", 1
			}
			if got := w.states(); got != want || postCount(d) != posts {
				t.Errorf("%s, %d messages left; want %s, %d", got, postCount(d), want, posts)
			}
			if name == "429 for 61 min" && questions(d) != 0 {
				t.Errorf("%d questions though nothing can have arrived", questions(d))
			}
			if !c.sent && w.text("SELECT reason <> '' FROM messages") != "true" {
				t.Error("failed without a reason")
			}
		})
	}
}

// Row 8: the hour ends while the message is held and waits for its slot.
func TestNoRequestLeavesAfterTheHour(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 1)
	w.campaign(1, 1, one)
	w.history("true", unanswered(time.Hour-2*time.Second))
	held := w.holdSlots()
	d := open(t, asked(saysCancelled, accepted))
	r := w.send(d.url)
	r.until("taken", func() bool { return w.text("SELECT attempt FROM messages") == "2" })
	time.Sleep(2500 * time.Millisecond)
	held.Rollback(context.Background())
	r.until("a final state", func() bool { return w.states() != "sending 1" })
	if got := w.states(); got != "failed 1" || postCount(d) != 0 {
		t.Errorf("%s, %d messages left; want failed 1, 0", got, postCount(d))
	}
}

// Row 8: the next try is never after the end of the hour.
func TestTheWaitDoesNotPassTheEndOfTheHour(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 1)
	w.campaign(1, 1, one)
	earlier := []attempt{unanswered(time.Hour - 30*time.Second)}
	for range 8 { // the next wait would be 200 to 300 s
		earlier = append(earlier, unanswered(time.Minute))
	}
	w.history("true", earlier...)
	d := open(t, asked(saysCancelled, reply(503, `{}`)))
	r := w.send(d.url)
	r.until("the request and its end", func() bool { return postCount(d) == 1 && w.ended(9) > 0 })
	const past = `SELECT round(extract(epoch FROM m.next_at - a.sent_at - interval '1 hour'), 2)
		FROM messages m JOIN attempts a ON a.message_id = m.id AND a.number = 1`
	if w.states() == "sending 1" && w.text("SELECT ("+past+") <= 0.5") != "true" {
		t.Errorf("the next try is %s s after the end of the hour", w.text(past))
	}
}

// Row 9: another 4xx is not retried.
func TestA4xxIsNotTriedAgain(t *testing.T) {
	t.Parallel()
	for _, status := range []int{400, 401, 402, 403, 404, 405, 409, 410, 413, 415, 422, 451} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			d := open(t, asked(saysCancelled, reply(status, `{"error":"no"}`)))
			r := w.send(d.url)
			r.until("an outcome", w.answered)
			time.Sleep(300 * time.Millisecond)
			if states, outcomes := w.states(), w.outcomes(); states != "failed 1" || outcomes != "refused" {
				t.Errorf("%s, outcomes %q; want failed 1, refused", states, outcomes)
			}
			if w.text("SELECT reason <> '' FROM messages") != "true" {
				t.Error("failed without a reason")
			}
			if n := d.count(); n != 1 {
				t.Errorf("%d requests, want 1", n)
			}
		})
	}
}

// Row 9 and path 18: a 4xx after an attempt that may have arrived is not final:
// the provider is told to cancel first, at once.
func TestA4xxAfterALostAnswerIsAskedAboutBeforeItIsFinal(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		status int
		record http.HandlerFunc
		state  string
	}{
		"400":                    {400, saysCancelled, "failed"},
		"401":                    {401, saysCancelled, "failed"},
		"403":                    {403, saysCancelled, "failed"},
		"404":                    {404, saysCancelled, "failed"},
		"409":                    {409, saysCancelled, "failed"},
		"422":                    {422, saysCancelled, "failed"},
		"422, but it was sent":   {422, reply(200, `{"state":"accepted","id":1}`), "sent"},
		"401, and it was sent":   {401, reply(200, `{"state":"accepted","id":1}`), "sent"},
		"401, and it is refused": {401, reply(200, `{"state":"refused","reason":"address_rejected"}`), "failed"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", unanswered(minutes10))
			d := open(t, asked(c.record, reply(c.status, `{"error":"no"}`)))
			r := w.send(d.url)
			r.until("a final state", func() bool { return w.states() != "sending 1" })
			w.atOnce(d)
			if got := w.states(); got != c.state+" 1" {
				t.Errorf("%s, want %s 1", got, c.state)
			}
			if p, q := postCount(d), questions(d); p != 1 || q != 1 {
				t.Errorf("%d messages and %d questions, want 1 and 1", p, q)
			}
		})
	}
}

// atOnce fails unless the cancel followed the last message within 5 s.
func (w world) atOnce(d *door) {
	w.t.Helper()
	var posted, cancelled time.Time
	for _, a := range d.arrivals() {
		switch {
		case a.path == "/messages":
			posted = a.at
		case isCancel(a.path):
			cancelled = a.at
		}
	}
	if after := cancelled.Sub(posted); cancelled.IsZero() || after > 5*time.Second {
		w.t.Errorf("the cancel left %s after the message, want at once", after)
	}
}

// agrees fails unless the provider has accepted exactly what is "sent" here.
func (w world) agrees(records *pgxpool.Pool) {
	w.t.Helper()
	here := w.text(`SELECT string_agg(c.send_key || ':' || m.person_id || ':' || m.channel, ','
			ORDER BY c.send_key || ':' || m.person_id || ':' || m.channel COLLATE "C")
		FROM messages m JOIN campaigns c ON c.id = m.campaign_id WHERE m.state = 'sent'`)
	var there string
	if err := records.QueryRow(context.Background(), `SELECT coalesce(string_agg(key, ',' ORDER BY key COLLATE "C"), '')
		FROM messages WHERE state = 'accepted'`).Scan(&there); err != nil {
		w.t.Fatal(err)
	}
	if here != there {
		w.t.Errorf("sent here: %q; accepted by the provider: %q", here, there)
	}
}

// lost handles the request and then loses the answer.
func lost(h http.Handler) http.HandlerFunc {
	return func(_ http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(httptest.NewRecorder(), r)
		panic(http.ErrAbortHandler)
	}
}

// Row 10: the permanent refusal of the provider is never sent again.
func TestThePermanentRefusalOfTheProviderIsFinal(t *testing.T) {
	t.Parallel()
	refuseAll := func(provider.Message) provider.Outcome { return provider.Permanent }
	t.Run("answered", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t, 1)
		w.campaign(1, 1, one)
		h, records := mock(t, refuseAll)
		d := open(t, h)
		r := w.send(d.url)
		r.until("failed", func() bool { return w.states() == "failed 1" })
		w.exec("UPDATE messages SET next_at = now()")
		time.Sleep(time.Second)
		if n := d.count(); n != 1 || w.outcomes() != "refused" {
			t.Errorf("%d requests, outcomes %q", n, w.outcomes())
		}
		w.agrees(records)
	})
	t.Run("the answer lost", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t, 1)
		w.campaign(1, 1, one)
		var seen atomic.Int32
		h, records := mock(t, func(provider.Message) provider.Outcome {
			seen.Add(1)
			return provider.Permanent
		})
		d := open(t, asked(h, first(lost(h), h)))
		r := w.send(d.url)
		r.until("a final state", w.allFinal)
		w.atOnce(d)
		if got := w.states(); got != "failed 1" || postCount(d) != 2 || questions(d) != 1 {
			t.Errorf("%s, %d messages, %d questions; want failed 1, 2, 1", got, postCount(d), questions(d))
		}
		w.agrees(records)
	})
}
