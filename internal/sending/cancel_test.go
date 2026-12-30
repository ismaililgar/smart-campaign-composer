package sending_test

// Ticket 24: a message is cancelled at the provider before it is closed, and
// after that nothing of it is delivered.

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/provider"
	"campaign-composer/internal/sending"
)

const goneCancelled = `{"state":"cancelled"}`

// Row 4: requests held in the network, closed by an earlier refusal or by the
// end of the hour, and then let through. Permission and stop have their own
// tests.
func TestRequestsHeldAreNotDeliveredAfterARefusalOrTheHour(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		close func(w world)
	}{
		"refused": {func(w world) {
			w.exec(`INSERT INTO attempts (message_id, number, leased_at, sent_at, ended_at, outcome)
				SELECT id, 2, now(), now(), now(), 'refused' FROM messages`)
			w.exec("UPDATE messages SET attempt = 2")
		}},
		"hour over": {func(w world) { w.age(61 * time.Minute) }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 5)
			w.campaign(1, 5, one)
			h, records := mock(t, nil)
			d := open(t, h)
			network := between(t, d.url)
			network.keep()
			network.stall()
			r := start(t, w.workerPool(8), network.url, sending.Options{Timeout: 1500 * time.Millisecond})
			t.Cleanup(network.open)
			r.until("5 given up", func() bool {
				return w.text("SELECT count(*) FROM attempts WHERE outcome = 'unknown'") == "5"
			})
			network.open() // new connections pass, what was given up stays
			c.close(w)     // at least 2 s before the next try
			r.arrivesLate(w, network, records, d, "failed 5")
		})
	}
}

// Rows 4 and 6: the answer to the cancel is lost, or is a 503, and the
// permission comes back. The message is never sent again.
func TestAfterACancelWithoutAnAnswerThePermissionComingBackSendsNothing(t *testing.T) {
	t.Parallel()
	for name, fails := range map[string]func(provider http.Handler) http.Handler{
		"the answer lost": func(h http.Handler) http.Handler { return lost(h) },
		"503":             func(http.Handler) http.Handler { return reply(503, `{}`) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", unanswered(minutes10))
			w.exec("UPDATE people SET sms_permission = false")
			h, records := mock(t, nil)
			d := open(t, asked(first(fails(h), h), h))
			r := w.send(d.url)
			r.until("an outcome of the second attempt", func() bool { return w.ended(1) == 1 })
			if got := w.text("SELECT outcome FROM attempts WHERE number = 2"); got != "no_answer" {
				t.Errorf("outcome of the first cancel: %q, want no_answer", got)
			}
			w.exec("UPDATE people SET sms_permission = true")
			w.exec("UPDATE messages SET next_at = now() WHERE state = 'sending'")
			r.until("a final state", func() bool { return w.states() != "sending 1" })
			if got, p, q := w.states(), postCount(d), questions(d); got != "skipped 1" || p != 0 || q != 2 {
				t.Errorf("%s, %d messages, %d cancels; want skipped 1, 0, 2", got, p, q)
			}
			if n := w.delivered(records); n != 0 {
				t.Errorf("%d delivered, want 0", n)
			}
		})
	}
}

// Row 5: the worker dies after the cancel reached the provider and before its
// result is written. The next one ends the message the same way, also when the
// permission is back: then the send gets 410.
func TestAWorkerThatDiesAfterTheCancel(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		back           bool
		posts, cancels int
		outcomes       string
	}{
		"no permission":   {false, 0, 2, "unknown - no_record"},
		"permission back": {true, 1, 1, "unknown - refused"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", unanswered(minutes10))
			w.exec("UPDATE people SET sms_permission = false")
			h, records := mock(t, nil)
			// The lease is over before the worker hears of the cancel: what it
			// writes then is refused, as if it had died.
			dies := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				h.ServeHTTP(httptest.NewRecorder(), r)
				if c.back {
					w.exec("UPDATE people SET sms_permission = true")
				}
				w.expire()
				panic(http.ErrAbortHandler)
			})
			d := open(t, asked(first(dies, h), h))
			r := w.send(d.url)
			if !r.comes(func() bool { return w.states() != "sending 1" }) {
				t.Errorf("%s after %d cancels, want skipped 1", w.states(), questions(d))
			}
			if got, p, q := w.states(), postCount(d), questions(d); got != "skipped 1" || p != c.posts || q != c.cancels {
				t.Errorf("%s, %d messages, %d cancels; want skipped 1, %d, %d", got, p, q, c.posts, c.cancels)
			}
			if got := w.outcomes(); got != c.outcomes {
				t.Errorf("outcomes %q, want %q", got, c.outcomes)
			}
			if n := w.delivered(records); n != 0 {
				t.Errorf("%d delivered, want 0", n)
			}
		})
	}
}

// Rows 6 and 22: only 200 with "cancelled", "accepted" or "refused" answers a
// cancel. Anything else is repeated, the message is never called "cancelled",
// "skipped" or "failed", and after 70 minutes it is uncertain.
func TestWhatIsNoAnswerToACancel(t *testing.T) {
	t.Parallel()
	type unheard struct {
		cancel  http.HandlerFunc
		cause   string // why it is cancelled: "" no permission, "stop", "hour", "refused"
		earlier []attempt
	}
	cases := map[string]unheard{}
	for name, answer := range map[string]http.HandlerFunc{
		"400":                     reply(400, `{"error":"key is unusable"}`),
		"401":                     reply(401, `{}`),
		"403":                     reply(403, goneCancelled),
		"404 of a web server":     reply(404, "404 page not found\n"),
		"404 no record":           reply(404, `{"error":"no record of the key"}`),
		"404 cancelled":           reply(404, goneCancelled),
		"405":                     reply(405, "Method Not Allowed\n"),
		"409":                     reply(409, `{}`),
		"410 cancelled":           reply(410, goneCancelled),
		"410 accepted":            reply(410, saysAccepted),
		"422 refused":             reply(422, saysRefused),
		"500":                     reply(500, `{}`),
		"501":                     reply(501, `{}`),
		"502":                     reply(502, goneCancelled),
		"503":                     reply(503, `{}`),
		"504":                     reply(504, ""),
		"201 cancelled":           reply(201, goneCancelled),
		"202 cancelled":           reply(202, goneCancelled),
		"204":                     reply(204, ""),
		"200 nothing":             reply(200, ""),
		"200 empty object":        reply(200, `{}`),
		"200 null":                reply(200, `null`),
		"200 a list":              reply(200, `[{"state":"cancelled"}]`),
		"200 a word":              reply(200, "cancelled"),
		"200 cut short":           reply(200, `{"state":"cancelled"`),
		"200 another state":       reply(200, `{"state":"pending"}`),
		"200 not the same word":   reply(200, `{"state":"Cancelled"}`),
		"200 the state a number":  reply(200, `{"state":1}`),
		"200 no record":           reply(200, `{"error":"no record of the key"}`),
		"200 cancelled elsewhere": reply(200, `{"result":"cancelled"}`),
	} {
		cases[name] = unheard{cancel: answer, earlier: []attempt{unanswered(minutes10)}}
	}
	for _, status := range []struct {
		name   string
		answer http.HandlerFunc
	}{
		{"404", reply(404, `{"error":"no record of the key"}`)},
		{"405", reply(405, "")},
		{"501", reply(501, "")},
	} {
		cases[status.name+", stopped"] = unheard{status.answer, "stop", []attempt{unanswered(minutes10)}}
		cases[status.name+", hour over"] = unheard{status.answer, "hour", []attempt{unanswered(minutes61)}}
		cases[status.name+", refused"] = unheard{status.answer, "refused",
			[]attempt{unanswered(minutes10), answeredAs("refused", minutes5)}}
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", c.earlier...)
			switch c.cause {
			case "":
				w.exec("UPDATE people SET sms_permission = false")
			case "stop":
				w.stop(1)
			}
			d := open(t, asked(c.cancel, accepted))
			r := w.send(d.url)
			r.until("an end of the attempt", func() bool { return w.ended(len(c.earlier)) > 0 })
			last := w.text("SELECT outcome FROM attempts ORDER BY number DESC LIMIT 1")
			if got, q := w.states(), questions(d); got != "sending 1" || last != "no_answer" || q != 1 {
				t.Fatalf("%s, outcome %q, %d cancels; want sending 1, no_answer, 1", got, last, q)
			}
			w.age(70 * time.Minute)
			r.until("a final state", func() bool { return w.states() != "sending 1" })
			if got, p := w.states(), postCount(d); got != "uncertain 1" || p != 0 {
				t.Errorf("%s, %d messages; want uncertain 1, 0", got, p)
			}
		})
	}
}

// The provider's own 410 to a message: its key was cancelled, so it is skipped,
// without a cancel, also after an earlier answer was lost.
func TestA410ThatSaysCancelledSkipsTheMessage(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		lostBefore bool
		body       string
		outcomes   string
	}{
		"the first request":   {false, goneCancelled, "refused"},
		"with more beside it": {false, `{"state":"cancelled","id":7}`, "refused"},
		"after a lost answer": {true, goneCancelled, "unknown refused"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			if c.lostBefore {
				w.history("true", unanswered(minutes10))
			}
			d := open(t, asked(saysCancelled, reply(410, c.body)))
			r := w.send(d.url)
			if !r.comes(func() bool { return w.states() == "skipped 1" }) {
				t.Errorf("%s, want skipped 1", w.states())
			}
			time.Sleep(300 * time.Millisecond)
			if got, n := w.outcomes(), d.count(); got != c.outcomes || n != 1 {
				t.Errorf("outcomes %q after %d requests; want %q after 1", got, n, c.outcomes)
			}
			if got := w.text("SELECT reason FROM messages"); !strings.Contains(got, "permission") {
				t.Errorf("reason %q does not speak of the permission", got)
			}
		})
	}
}

// Any other 410 is a refusal as another 4xx is.
func TestA410ThatDoesNotSayCancelledIsARefusal(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"empty":            "",
		"not JSON":         "cancelled",
		"an error":         `{"error":"gone"}`,
		"an empty object":  `{}`,
		"another state":    saysAccepted,
		"not the same":     `{"state":"Cancelled"}`,
		"cancelled, cut":   `{"state":"cancelled"`,
		"cancelled, error": `{"error":"cancelled"}`,
	} {
		t.Run(name+", the first request", func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			d := open(t, asked(saysCancelled, reply(410, body)))
			r := w.send(d.url)
			r.until("a final state", w.allFinal)
			if got, o, n := w.states(), w.outcomes(), d.count(); got != "failed 1" || o != "refused" || n != 1 {
				t.Errorf("%s, outcomes %q, %d requests; want failed 1, refused, 1", got, o, n)
			}
		})
		t.Run(name+", after a lost answer", func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", unanswered(minutes10))
			d := open(t, asked(saysCancelled, reply(410, body)))
			r := w.send(d.url)
			if !r.comes(func() bool { return w.states() == "failed 1" }) {
				t.Errorf("%s, want failed 1", w.states())
			}
			if p, q := postCount(d), questions(d); p != 1 || q != 1 {
				t.Errorf("%d messages and %d cancels, want 1 and 1", p, q)
			}
		})
	}
}

// "cancelled" counts only with 410: with another 4xx it is a refusal.
func TestAnotherStatusThatSaysCancelledIsARefusal(t *testing.T) {
	t.Parallel()
	for name, status := range map[string]int{"400": 400, "404": 404, "409": 409, "422": 422} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			d := open(t, asked(saysCancelled, reply(status, goneCancelled)))
			r := w.send(d.url)
			r.until("a final state", w.allFinal)
			if got := w.states(); got != "failed 1" {
				t.Errorf("%s, want failed 1", got)
			}
		})
	}
}

// Row 23: the result is not known, the permission is there and the campaign
// runs. It is sent again with the same key, and delivered once.
func TestWhatIsNotKnownIsSentAgainAndDeliveredOnce(t *testing.T) {
	t.Parallel()
	for name, outcome := range map[string]provider.Outcome{"the answer lost": provider.Dropped, "503": provider.Temporary} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			var seen atomic.Int32
			h, records := mock(t, func(provider.Message) provider.Outcome {
				if seen.Add(1) == 1 {
					return outcome
				}
				return provider.Normal
			})
			d := open(t, h)
			w.send(d.url).until("sent", func() bool { return w.states() == "sent 1" })
			got := slices.DeleteFunc(d.arrivals(), func(a arrival) bool { return a.path == "/readyz" })
			if len(got) != 2 || got[0].path != "/messages" || got[1].path != "/messages" || got[0].Key != got[1].Key {
				t.Errorf("requests %+v, want the message twice with one key", got)
			}
			if n := w.delivered(records); n != 1 {
				t.Errorf("%d delivered, want 1", n)
			}
			w.agrees(records)
		})
	}
}

// Row 23: permission and stop are seen between two tries, also after the second.
func TestPermissionAndStopAreCheckedBeforeEveryTry(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		close func(w world)
		state string
	}{
		"withdrawn": {func(w world) { w.exec("UPDATE people SET sms_permission = false") }, "skipped 1"},
		"stopped":   {func(w world) { w.stop(1) }, "cancelled 1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			h, records := mock(t, func(provider.Message) provider.Outcome { return provider.Temporary })
			d := open(t, h)
			r := w.send(d.url)
			r.until("the second failure", func() bool {
				return w.text("SELECT count(*) FROM attempts WHERE number = 2 AND ended_at IS NOT NULL") == "1"
			})
			c.close(w)
			w.exec("UPDATE messages SET next_at = now() WHERE state = 'sending'")
			if !r.comes(func() bool { return w.states() == c.state }) {
				t.Errorf("%s, want %s", w.states(), c.state)
			}
			if p, q := postCount(d), questions(d); p != 2 || q != 1 {
				t.Errorf("%d messages and %d cancels, want 2 and 1", p, q)
			}
			if n := w.delivered(records); n != 0 {
				t.Errorf("%d delivered, want 0", n)
			}
		})
	}
}

// Row 24: the hour is over and the permission is there. The message is
// cancelled, and only the answer says what it is. The cancel has no body.
func TestAfterTheHourTheCancelDecides(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		cancel http.HandlerFunc
		state  string
	}{
		"cancelled": {saysCancelled, "failed 1"},
		"accepted":  {reply(200, saysAccepted), "sent 1"},
		"no answer": {reply(503, `{}`), "uncertain 1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", unanswered(minutes61))
			d := open(t, asked(c.cancel, accepted))
			r := w.send(d.url)
			r.until("an end of the attempt", func() bool { return w.ended(1) > 0 })
			if name == "no answer" {
				if got := w.states(); got != "sending 1" {
					t.Errorf("%s 61 min after the first request, want sending 1", got)
				}
				w.age(10 * time.Minute)
				r.until("a final state", func() bool { return w.states() != "sending 1" })
			}
			if got, p := w.states(), postCount(d); got != c.state || p != 0 {
				t.Errorf("%s, %d messages; want %s, 0", got, p, c.state)
			}
			for _, a := range d.arrivals() {
				if a.path != "/readyz" && (a.method != "POST" || !isCancel(a.path) || a.raw != "") {
					t.Errorf("request %s %s with %q, want a cancel without a body", a.method, a.path, a.raw)
				}
			}
		})
	}
}
