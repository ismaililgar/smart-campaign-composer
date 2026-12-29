package sending_test

// A message that may have arrived is asked for at the provider before it is
// closed.

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/provider"
	"campaign-composer/internal/sending"
)

const (
	saysAccepted = `{"state":"accepted","id":1}`
	saysRefused  = `{"state":"refused","reason":"Ayşe +900000000001"}`
)

// Path: with permission, within the hour and not stopped, nothing is asked.
func TestWithPermissionAMessageIsSentAgainWithoutAQuestion(t *testing.T) {
	t.Parallel()
	for name, earlier := range map[string]attempt{
		"no answer": unanswered(minutes10),
		"503":       answeredAs("unavailable", minutes10),
		"a crash":   {"", minutes10, 0},
		"just now":  unanswered(time.Second),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", earlier)
			d := open(t, asked(noRecordOfIt, accepted))
			w.send(d.url).until("sent", func() bool { return w.states() == "sent 1" })
			if p, q := postCount(d), questions(d); p != 1 || q != 0 {
				t.Errorf("%d messages and %d questions, want 1 and 0", p, q)
			}
		})
	}
}

// Row 11: without permission it is not sent again. What cannot have arrived is
// skipped at once.
func TestWhatCannotHaveArrivedIsSkippedWithoutAQuestion(t *testing.T) {
	t.Parallel()
	for name, earlier := range map[string][]attempt{
		"429":                 {answeredAs("rate_limited", time.Second)},
		"never sent":          {{"not_sent", time.Second, 0}},
		"429, never sent":     {answeredAs("rate_limited", time.Minute), {"not_sent", time.Second, 0}},
		"never sent, 429 old": {{"not_sent", minutes61, 0}, answeredAs("rate_limited", time.Second)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", earlier...)
			w.exec("UPDATE people SET sms_permission = false")
			d := open(t, asked(noRecordOfIt, accepted))
			w.send(d.url).until("a final state", func() bool { return w.states() != "sending 1" })
			if got := w.states(); got != "skipped 1" || d.count() != 0 {
				t.Errorf("%s, %d requests; want skipped 1, 0", got, d.count())
			}
		})
	}
}

// Row 12 and rule 6: the answer about the message decides; without a record
// the cause of the closing does.
func TestTheRecordOfTheProviderDecides(t *testing.T) {
	t.Parallel()
	for cause, c := range map[string]struct {
		earlier   []attempt
		withdrawn bool
		without   string // the state with no record
	}{
		"withdrawn": {[]attempt{unanswered(minutes10)}, true, "skipped"},
		"hour over": {[]attempt{unanswered(minutes61)}, false, "failed"},
		"refused":   {[]attempt{unanswered(minutes10), answeredAs("refused", minutes5)}, false, "failed"},
		"429 after": {[]attempt{unanswered(minutes10), answeredAs("rate_limited", minutes5)}, true, "skipped"},
	} {
		for answer, a := range map[string]struct {
			record http.HandlerFunc
			state  string
		}{
			"accepted":  {reply(200, saysAccepted), "sent"},
			"refused":   {reply(200, saysRefused), "failed"},
			"no record": {noRecordOfIt, c.without},
		} {
			t.Run(cause+", "+answer, func(t *testing.T) {
				t.Parallel()
				w := newWorld(t, 1)
				w.campaign(1, 1, one)
				w.history("true", c.earlier...)
				if c.withdrawn {
					w.exec("UPDATE people SET sms_permission = false")
				}
				d := open(t, asked(a.record, accepted))
				w.send(d.url).until("a final state", func() bool { return w.states() != "sending 1" })
				if got := w.states(); got != a.state+" 1" {
					t.Errorf("%s, want %s 1", got, a.state)
				}
				key := w.text(`SELECT c.send_key || ':1:sms' FROM campaigns c`)
				got := d.arrivals()
				if len(got) != 1 || got[0].method != "GET" || got[0].path != "/messages/"+key {
					t.Errorf("requests %+v, want one question about %s", got, key)
				}
				reason := w.text("SELECT reason FROM messages")
				if a.state == "failed" && reason == "" {
					t.Error("failed without a reason")
				}
				if strings.Contains(reason, "Ayşe") || strings.Contains(reason, "900000000001") {
					t.Errorf("the reason quotes the person: %q", reason)
				}
			})
		}
	}
}

// Rows 11 and 12 with the provider itself: what it accepted is "sent", and
// nothing else is.
func TestAfterAWithdrawalTheStateMatchesTheRecords(t *testing.T) {
	t.Parallel()
	for outcome, state := range map[provider.Outcome]string{
		provider.Dropped: "sent", provider.Temporary: "skipped", provider.Permanent: "failed",
	} {
		t.Run(string(outcome), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, "email")
			h, records := mock(t, func(provider.Message) provider.Outcome { return outcome })
			post := h
			if outcome == provider.Permanent {
				post = lost(h)
			}
			d := open(t, asked(h, post))
			r := w.send(d.url)
			r.until("a first outcome", w.answered)
			w.exec("UPDATE people SET email_permission = false")
			w.age(2 * time.Minute)
			r.until("a final state", func() bool { return w.states() != "sending 1" })
			if got := w.states(); got != state+" 1" || postCount(d) != 1 || questions(d) != 1 {
				t.Errorf("%s, %d messages, %d questions; want %s 1, 1, 1", got, postCount(d), questions(d), state)
			}
			w.agrees(records)
		})
	}
}

// Row 13 and path 17: anything but the two records and the provider's own "no
// record" is no answer. It is asked again, and after 70 minutes it is
// uncertain.
func TestAQuestionWithoutAnAnswerIsAskedAgain(t *testing.T) {
	t.Parallel()
	slow := func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}
	for name, answer := range map[string]http.HandlerFunc{
		"503":                  reply(503, `{"error":"no record of the key"}`),
		"500":                  reply(500, `{}`),
		"401":                  reply(401, `{}`),
		"a timeout":            slow,
		"cut":                  func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
		"404 without a body":   reply(404, ""),
		"404 of a web server":  reply(404, "404 page not found\n"),
		"404 of another error": reply(404, `{"error":"not found"}`),
		"404 empty object":     reply(404, `{}`),
		"200 empty object":     reply(200, `{}`),
		"200 another state":    reply(200, `{"state":"pending"}`),
		"200 not JSON":         reply(200, "accepted"),
		"200 no record":        reply(200, `{"error":"no record of the key"}`),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", unanswered(minutes10))
			w.exec("UPDATE people SET sms_permission = false")
			d := open(t, asked(answer, accepted))
			r := start(t, w.workerPool(8), d.url, sending.Options{Timeout: 500 * time.Millisecond})
			again := func(n int) {
				t.Helper()
				r.until("a question and its end", func() bool { return questions(d) >= n && w.ended(n) > 0 && w.idle() })
				if got, outcome := w.states(), w.text("SELECT outcome FROM attempts ORDER BY number DESC LIMIT 1"); got != "sending 1" || outcome != "no_answer" {
					t.Fatalf("after question %d: %s, outcome %q; want sending 1, no_answer", n, got, outcome)
				}
			}
			again(1)
			if got := w.text(`SELECT m.next_at - a.ended_at BETWEEN interval '1.95 seconds' AND interval '300.5 seconds'
				FROM messages m JOIN attempts a ON a.message_id = m.id AND a.number = m.attempt`); got != "true" {
				t.Errorf("not asked again after a growing wait (%q)", got)
			}
			w.exec("UPDATE messages SET next_at = now()")
			again(2)
			w.age(70 * time.Minute)
			r.until("a final state", func() bool { return w.states() != "sending 1" })
			if got := w.states(); got != "uncertain 1" || postCount(d) != 0 {
				t.Errorf("%s, %d messages; want uncertain 1, 0", got, postCount(d))
			}
		})
	}
}

// Row 13: the 70 minutes, and a provider that is not there.
func TestAQuestionIsGivenUpAfter70Minutes(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		ago  time.Duration
		away bool
		want string
	}{
		"69 min":       {69 * time.Minute, false, "sending 1"},
		"71 min":       {71 * time.Minute, false, "uncertain 1"},
		"69 min, away": {69 * time.Minute, true, "sending 1"},
		"71 min, away": {71 * time.Minute, true, "uncertain 1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", unanswered(c.ago))
			d := open(t, asked(reply(503, `{}`), accepted))
			url := d.url
			if c.away {
				server := httptest.NewServer(accepted)
				server.Close()
				url = server.URL
			}
			r := w.send(url)
			r.until("an end", func() bool { return w.ended(1) > 0 || w.states() != "sending 1" })
			time.Sleep(300 * time.Millisecond)
			if got := w.states(); got != c.want || postCount(d) != 0 {
				t.Errorf("%s, %d messages; want %s, 0", got, postCount(d), c.want)
			}
		})
	}
}

// Row 13: the wait before the next question grows.
func TestTheWaitBeforeTheNextQuestionGrows(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 1)
	w.campaign(1, 1, one)
	earlier := []attempt{unanswered(minutes10)}
	for range 6 {
		earlier = append(earlier, attempt{"no_answer", time.Minute, 0})
	}
	w.history("true", earlier...)
	w.exec("UPDATE people SET sms_permission = false")
	d := open(t, asked(reply(503, `{}`), accepted))
	r := w.send(d.url)
	r.until("the question and its end", func() bool { return questions(d) == 1 && w.ended(7) > 0 })
	least, most, n := w.waits()
	if n != 1 || least < 30 || most > 300.5 {
		t.Errorf("%d messages wait %.1f s after the 7th question, want 30 to 300 s", n, least)
	}
}

// Row 14: asked no earlier than 10 s after the request left, also when the
// connection dropped at once; and "no record" then does not close it yet.
func TestNotAskedWithin10SecondsOfTheRequest(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		outcome, state string
	}{
		"503":     {"unavailable", "skipped 1"},
		"dropped": {"unknown", "sending 1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", answeredAs(c.outcome, 8*time.Second))
			left := time.Now().Add(-8 * time.Second)
			w.exec("UPDATE people SET sms_permission = false")
			d := open(t, asked(noRecordOfIt, accepted))
			r := w.send(d.url)
			r.until("a question and its end", func() bool { return questions(d) > 0 && w.ended(1) > 0 })
			time.Sleep(300 * time.Millisecond)
			if after := d.arrivals()[0].at.Sub(left); after < 10*time.Second-100*time.Millisecond {
				t.Errorf("asked %s after the request", after)
			}
			if got := w.states(); got != c.state || postCount(d) != 0 {
				t.Errorf("%s, %d messages; want %s, 0", got, postCount(d), c.state)
			}
		})
	}
}

// Path 15: a question is exactly one request, also when the provider closes a
// connection that was kept open just as it arrives.
func TestAQuestionIsOneRequest(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 3)
	var mu sync.Mutex
	used := map[string]bool{}
	d := open(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/readyz" {
			accepted(rw, r)
			return
		}
		mu.Lock()
		again := used[r.RemoteAddr]
		used[r.RemoteAddr] = true
		mu.Unlock()
		switch {
		case again:
			panic(http.ErrAbortHandler)
		case r.Method == "GET":
			rw.Header().Set("Content-Type", "application/json")
			rw.WriteHeader(404)
			io.WriteString(rw, `{"error":"no record of the key"}`)
		default:
			accepted(rw, r)
		}
	}))
	// Person 1 is sent first, then two questions one after the other, a second
	// apart.
	for person := 1; person <= 3; person++ {
		w.campaign(person, person, one)
	}
	for person := 2; person <= 3; person++ {
		w.history("person_id = "+strconv.Itoa(person), unanswered(minutes10))
		w.exec("UPDATE messages SET next_at = now() + $1 * interval '1 second' WHERE person_id = $2", person-1, person)
	}
	w.exec("UPDATE people SET sms_permission = false WHERE id > 1")
	r := w.send(d.url)
	r.until("all final", func() bool { return w.states() == "sent 1, skipped 2" })
	time.Sleep(200 * time.Millisecond)
	if n, q := postCount(d), questions(d); n != 1 || q != 2 {
		t.Errorf("%d messages and %d questions on the wire, want 1 and 2", n, q)
	}
}

// Row 15 and S1: questions and messages together stay within the limit while
// the network stands still. Not in parallel: it measures the limit.
func TestQuestionsAndMessagesTogetherStayWithinTheLimit(t *testing.T) {
	const each = 300
	w := newWorld(t, 2*each)
	w.campaign(1, 2*each, one)
	w.history("person_id % 2 = 1", unanswered(minutes10))
	w.exec("UPDATE people SET sms_permission = false WHERE id % 2 = 1")
	h, records := mock(t, nil)
	d := open(t, h)
	network := between(t, d.url)
	var senders []running
	for range 4 {
		senders = append(senders, start(t, w.workerPool(8), network.url, sending.Options{}))
	}
	t.Cleanup(network.open)
	senders[0].until("150 requests", func() bool { return postCount(d)+questions(d) >= 150 })
	left := network.left("POST /messages") + network.left("GET /messages/")
	network.stall()
	time.Sleep(time.Second)
	if held := network.left("POST /messages") + network.left("GET /messages/") - left; held < 5 {
		t.Errorf("the stall held %d requests: it proves nothing", held)
	}
	network.open()
	senders[0].until("all final", func() bool {
		return w.text("SELECT count(*) FROM messages WHERE state IN ('queued', 'sending')") == "0"
	})
	for _, r := range senders {
		r.stop()
	}

	var all []time.Time
	about := map[string]int{}
	for _, a := range d.arrivals() {
		if strings.HasPrefix(a.path, "/messages") {
			all = append(all, a.at)
		}
		if a.method == "GET" && a.path != "/readyz" {
			about[a.path]++
		}
	}
	n := most(slices.Clone(all))
	t.Logf("most %d in a second", n)
	if n > 100 {
		t.Errorf("%d messages and questions arrived in one second", n)
	}
	var over int
	if err := records.QueryRow(t.Context(), "SELECT count(*) FROM requests WHERE outcome = 'over_limit'").Scan(&over); err != nil || over != 0 {
		t.Errorf("the provider refused %d for the limit (%v)", over, err)
	}
	if got := w.states(); got != "sent 300, skipped 300" {
		t.Errorf("%s", got)
	}
	if p, q := postCount(d), questions(d); p != each || q != each || len(about) != each {
		t.Errorf("%d messages, %d questions about %d keys; want %d of each", p, q, len(about), each)
	}
	w.agrees(records)
}

// Row 16, with a withdrawn permission: requests given up are still in the
// network and arrive 14 s later. "No record" meanwhile closes nothing.
func TestRequestsGivenUpThatArriveLateEndAsSent(t *testing.T) {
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
	r.until("5 requests", func() bool { return network.messagesLeft(one) == 5 })
	left := time.Now()
	time.Sleep(2500 * time.Millisecond) // given up
	w.exec("UPDATE people SET sms_permission = false")
	network.open() // new connections pass, what was given up stays
	r.until("5 questions", func() bool { return questions(d) >= 5 })
	time.Sleep(time.Until(left.Add(14 * time.Second)))
	if got := w.states(); got != "sending 5" || postCount(d) != 0 {
		t.Fatalf("before they arrive: %s, %d messages arrived; want sending 5, 0", got, postCount(d))
	}
	network.deliver()
	r.until("they arrive", func() bool {
		var n int
		err := records.QueryRow(t.Context(), "SELECT count(*) FROM messages").Scan(&n)
		return err == nil && n == 5
	})
	w.exec("UPDATE messages SET next_at = now() WHERE state = 'sending' AND waiting") // instead of the growing wait
	r.until("a final state", func() bool {
		return w.text("SELECT count(*) FROM messages WHERE state IN ('queued', 'sending')") == "0"
	})
	if got := w.states(); got != "sent 5" || postCount(d) != 5 {
		t.Errorf("%s, %d messages arrived; want sent 5, 5", got, postCount(d))
	}
	w.agrees(records)
}

// Row 13: also when the 70 minutes are over, as after a long stop of the
// workers, the message is asked about before it is closed.
func TestAMessageIsAskedAboutBeforeItIsClosedAlsoMuchLater(t *testing.T) {
	t.Parallel()
	for name, ago := range map[string]time.Duration{"71 min": 71 * time.Minute, "a day": 24 * time.Hour} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", unanswered(ago))
			d := open(t, asked(reply(200, saysAccepted), accepted))
			w.send(d.url).until("a final state", func() bool { return w.states() != "sending 1" })
			if got := w.states(); got != "sent 1" || postCount(d) != 0 || questions(d) != 1 {
				t.Errorf("%s, %d messages, %d questions; want sent 1, 0, 1", got, postCount(d), questions(d))
			}
		})
	}
}
