package sending_test

// What leaves for the provider, and what its answer makes of the message.

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"campaign-composer/internal/provider"
	"campaign-composer/internal/sending"
)

const one = "sms"

// expire ends the lease of what is being sent, instead of 60 s of waiting.
func (w world) expire() {
	w.t.Helper()
	w.exec("UPDATE messages SET next_at = now() WHERE state = 'sending'")
}

// Rows 10 and 14, also a campaign approved while the sender runs.
func TestEveryMessageReachesTheProviderAsStored(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 2)
	h, records := mock(t, nil)
	d := open(t, h)
	r := w.send(d.url)
	time.Sleep(100 * time.Millisecond) // nothing to send yet
	w.campaign(1, 2, "sms", "email")
	r.until("4 sent", func() bool { return w.states() == "sent 4" })

	want := w.text(`SELECT string_agg(concat_ws('|', c.send_key || ':' || m.person_id || ':' || m.channel,
		m.channel, m.address, m.subject, m.body), ';' ORDER BY m.person_id, m.channel)
		FROM messages m JOIN campaigns c ON c.id = m.campaign_id`)
	var got string
	err := records.QueryRow(context.Background(), `SELECT string_agg(concat_ws('|', key, channel, address, subject, body),
		';' ORDER BY split_part(key, ':', 2), channel) FROM messages WHERE state = 'accepted'`).Scan(&got)
	if err != nil || got != want {
		t.Errorf("the provider stored %q (%v), want %q", got, err, want)
	}
	for _, a := range d.arrivals() {
		if a.method != "POST" || a.path != "/messages" || !strings.HasPrefix(a.contentType, "application/json") {
			t.Errorf("request %s %s as %q", a.method, a.path, a.contentType)
		}
	}
	if n := d.count(); n != 4 {
		t.Errorf("%d requests for 4 messages", n)
	}
	if got := w.text(`SELECT count(*) FROM attempts WHERE number = 1 AND outcome = 'accepted'
		AND sent_at BETWEEN leased_at AND ended_at`); got != "4" {
		t.Errorf("%s of 4 attempts say accepted, with their times", got)
	}
}

// Row 10: every kind of answer, one request each.
func TestWhatEachAnswerMakesOfTheMessage(t *testing.T) {
	t.Parallel()
	const ok = `{"state":"accepted","id":1}`
	type c struct {
		answer         http.Handler
		outcome, state string
	}
	unknown := func(h http.Handler) c { return c{h, "unknown", "sending"} }
	unavailable := func(h http.Handler) c { return c{h, "unavailable", "sending"} }
	refused := func(status int, body string) c { return c{reply(status, body), "refused", "failed"} }
	drop := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
	cases := map[string]c{
		"accepted":          {reply(200, ok), "accepted", "sent"},
		"400":               refused(400, `{"error":"not a message"}`),
		"409":               refused(409, `{"error":"the key belongs to another content"}`),
		"422":               refused(422, `{"state":"refused","reason":"address_rejected"}`),
		"429":               {reply(429, `{"error":"too many requests"}`), "rate_limited", "sending"},
		"200 cut off":       unknown(reply(200, `{"state":"accep`)),
		"200 not JSON":      unknown(reply(200, "accepted")),
		"200 empty":         unknown(reply(200, "")),
		"200 another state": unknown(reply(200, `{"state":"pending"}`)),
		"200 refused":       unknown(reply(200, `{"state":"refused"}`)),
		"201":               unknown(reply(201, ok)),
		"202":               unknown(reply(202, ok)),
		"204":               unknown(reply(204, "")),
		"301":               unknown(reply(301, ok)),
		"401":               refused(401, ok),
		"404":               refused(404, ""),
		"500":               unavailable(reply(500, ok)),
		"503":               unavailable(reply(503, `{"error":"try again"}`)),
		"dropped before":    unknown(drop),
		"dropped in the middle": unknown(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100")
			io.WriteString(w, ok)
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		})),
		"no answer in time": unknown(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
				io.WriteString(w, ok)
			}
		})),
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			d := open(t, c.answer)
			timeout := 3 * time.Second
			if name == "no answer in time" {
				timeout = 300 * time.Millisecond
			}
			r := start(t, w.workerPool(4), d.url, sending.Options{Timeout: timeout})
			r.until("an outcome", w.answered)
			time.Sleep(200 * time.Millisecond)
			r.stop()
			if got, state := w.outcomes(), w.states(); got != c.outcome || state != c.state+" 1" {
				t.Errorf("outcome %q, %s; want %q, %s", got, state, c.outcome, c.state)
			}
			if n := d.count(); n != 1 {
				t.Errorf("%d requests, want 1", n)
			}
			if got := w.text(`SELECT sent_at IS NOT NULL AND ended_at IS NOT NULL FROM attempts`); got != "true" {
				t.Error("the attempt has no time of sending and of its end")
			}
			if c.state == "failed" && w.text("SELECT reason <> '' FROM messages") != "true" {
				t.Error("failed without a reason")
			}
			switch {
			case c.outcome == "rate_limited": // the message is due, its channel waits
				if w.text("SELECT coalesce(next_at <= clock_timestamp(), true) FROM messages") != "true" {
					t.Error("after a 429 the message is not due at once")
				}
				if w.text("SELECT blocked_until > clock_timestamp() FROM send_slots WHERE channel = 'sms'") != "true" {
					t.Error("after a 429 the channel does not wait")
				}
			case c.state == "sending": // the first retry
				if w.text(`SELECT m.next_at - a.ended_at BETWEEN interval '1.95 seconds' AND interval '3.05 seconds'
					FROM messages m JOIN attempts a ON a.message_id = m.id`) != "true" {
					t.Errorf("the next try is %s after the answer, want 2 to 3 s",
						w.text("SELECT m.next_at - a.ended_at FROM messages m JOIN attempts a ON a.message_id = m.id"))
				}
			}
		})
	}
}

func TestAProviderThatDoesNotListenLeavesTheOutcomeUnknown(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 1)
	w.campaign(1, 1, one)
	server := httptest.NewServer(accepted)
	server.Close()
	r := w.send(server.URL)
	r.until("an outcome", func() bool { return w.outcomes() == "unknown" })
	if got := w.states(); got != "sending 1" {
		t.Errorf("messages: %s", got)
	}
}

// Rows 14 and 15: after a lost answer and after a 503 the same request again.
func TestALaterAttemptSendsTheSameAndIsDeliveredOnce(t *testing.T) {
	t.Parallel()
	for _, outcome := range []provider.Outcome{provider.Dropped, provider.Temporary, provider.RateLimited} {
		t.Run(string(outcome), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, "email")
			var asked atomic.Int32
			h, records := mock(t, func(provider.Message) provider.Outcome {
				if asked.Add(1) == 1 {
					return outcome
				}
				return provider.Normal
			})
			d := open(t, h)
			r := w.send(d.url)
			r.until("a first outcome", w.answered)
			w.expire()
			r.until("sent", func() bool { return w.states() == "sent 1" })
			// After a cut connection the sender also asks whether the provider is ready.
			got := slices.DeleteFunc(d.arrivals(), func(a arrival) bool { return a.method == "GET" && a.path == "/readyz" })
			if len(got) != 2 || got[0].raw != got[1].raw || got[0].Key == "" {
				t.Errorf("%d requests: %+v", len(got), got)
			}
			var stored int
			if err := records.QueryRow(context.Background(), "SELECT count(*) FROM messages").Scan(&stored); err != nil || stored != 1 {
				t.Errorf("%d deliveries (%v), want 1", stored, err)
			}
		})
	}
}

func TestARedirectIsNotFollowed(t *testing.T) {
	t.Parallel()
	for _, status := range []int{301, 302, 303, 307, 308} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			target := open(t, accepted)
			d := open(t, http.RedirectHandler(target.url+"/messages", status))
			r := w.send(d.url)
			r.until("an outcome", func() bool { return w.outcomes() == "unknown" })
			r.stop()
			if d.count() != 1 || target.count() != 0 {
				t.Errorf("%d requests and %d at the target, want 1 and 0", d.count(), target.count())
			}
		})
	}
}

// The environment of a proxy is read once in a process, so the sending is done
// in one of its own. The provider is not on a loopback address, which a proxy
// is never used for.
func TestTheProxyOfTheEnvironmentIsNotUsed(t *testing.T) {
	const proxy = "http://127.0.0.1:1" // nobody listens
	if os.Getenv("SENDING_BEHIND_PROXY") == "" {
		t.Parallel()
		child := exec.Command(os.Args[0], "-test.run=^TestTheProxyOfTheEnvironmentIsNotUsed$")
		child.Env = append(os.Environ(), "SENDING_BEHIND_PROXY=1", "HTTP_PROXY="+proxy, "http_proxy="+proxy,
			"NO_PROXY=", "no_proxy=")
		if out, err := child.CombinedOutput(); err != nil {
			t.Errorf("behind a proxy: %v\n%s", err, out)
		}
		return
	}
	var listener net.Listener
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range addresses {
		if ip, ok := a.(*net.IPNet); ok && !ip.IP.IsLoopback() && ip.IP.To4() != nil {
			if listener, err = net.Listen("tcp", ip.IP.String()+":0"); err == nil {
				break
			}
		}
	}
	if listener == nil {
		t.Fatal("no address that is not loopback")
	}
	server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: accepted}}
	server.Start()
	t.Cleanup(server.Close)
	request, _ := http.NewRequest("POST", server.URL, nil)
	if used, err := http.ProxyFromEnvironment(request); used == nil || err != nil {
		t.Fatalf("the environment gives no proxy for %s", server.URL)
	}
	w := newWorld(t, 1)
	w.campaign(1, 1, one)
	w.send(server.URL).until("sent", func() bool { return w.states() == "sent 1" })
}

// A provider closes a connection that was kept open just as the next request
// arrives: that request is one attempt, not sent again by the client.
func TestARequestOnAClosedConnectionIsNotRepeated(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 2)
	var mu sync.Mutex
	used := map[string]bool{}
	var closed atomic.Int32
	d := open(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		mu.Lock()
		again := used[r.RemoteAddr]
		used[r.RemoteAddr] = true
		mu.Unlock()
		if again {
			closed.Add(1)
			panic(http.ErrAbortHandler)
		}
		accepted(rw, r)
	}))
	r := w.send(d.url)
	w.campaign(1, 1, one)
	r.until("the first sent", func() bool { return w.states() == "sent 1" })
	w.campaign(2, 2, one)
	r.until("the second tried", func() bool {
		return w.text("SELECT count(*) FROM attempts WHERE outcome IS NOT NULL") == "2"
	})
	time.Sleep(200 * time.Millisecond)
	// A look at whether the provider is ready is no message.
	posts := slices.DeleteFunc(d.arrivals(), func(a arrival) bool { return a.method == "GET" && a.path == "/readyz" })
	if n := len(posts); n != 2 {
		t.Errorf("%d requests for 2 attempts", n)
	}
	if closed.Load() == 1 && w.outcomes() != "accepted unknown" {
		t.Errorf("outcomes %q after the closed connection", w.outcomes())
	}
}

func TestAnAnswerWithoutEndIsNotReadToItsEnd(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 1)
	w.campaign(1, 1, one)
	var written atomic.Int64
	d := open(t, http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		chunk := []byte(strings.Repeat(" ", 64<<10))
		io.WriteString(rw, `{"state":`)
		for written.Load() < 256<<20 {
			n, err := rw.Write(chunk)
			written.Add(int64(n))
			if err != nil {
				return
			}
		}
	}))
	r := start(t, w.workerPool(4), d.url, sending.Options{Timeout: 10 * time.Second})
	r.until("an outcome", func() bool { return w.outcomes() == "unknown" })
	r.stop()
	if n := written.Load(); n > 32<<20 {
		t.Errorf("%d MiB of the answer were taken", n>>20)
	}
}

// Path 8: the answer of the provider may quote what it was sent.
func TestTheStoredReasonQuotesNothingOfThePerson(t *testing.T) {
	t.Parallel()
	const quoted = "Ayşe Yılmaz +900000000001 p1@example.com Metin 1 1 Ayşe"
	long := strings.Repeat("ş", 5000)
	for name, answer := range map[string]http.Handler{
		"422":      reply(422, `{"state":"refused","reason":"`+quoted+`"}`),
		"400":      reply(400, `{"error":"`+quoted+`"}`),
		"409":      reply(409, quoted),
		"short":    reply(422, `{"state":"refused","reason":"+900000000001"}`),
		"long":     reply(422, `{"state":"refused","reason":"`+long+`"}`),
		"503":      reply(503, `{"error":"`+quoted+`"}`),
		"200":      reply(200, `{"state":"`+quoted+`"}`),
		"a header": http.RedirectHandler("/"+strings.ReplaceAll(quoted, " ", "_"), 302),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			r := w.send(open(t, answer).url)
			r.until("an outcome", w.answered)
			r.stop()
			for _, table := range []string{"messages", "attempts"} {
				reason := w.text("SELECT reason FROM " + table)
				for _, part := range []string{"Ayşe", "Yılmaz", "900000000001", "example.com", "Metin"} {
					if strings.Contains(reason, part) {
						t.Errorf("reason of %s holds %q: %q", table, part, reason)
					}
				}
				if n := utf8.RuneCountInString(reason); n > 200 {
					t.Errorf("reason of %s is %d characters", table, n)
				}
			}
		})
	}
}
