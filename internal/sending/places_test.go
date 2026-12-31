package sending_test

// The places of the requests that wait, as the sender uses them.

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/db"
	"campaign-composer/internal/sending"
)

// freePlaces counts the slots a worker can take of SMS without giving one back:
// the places nobody holds, up to 11. It ends when none was given for 400 ms: a
// slow machine needs longer than that for all of them.
func (w world) freePlaces() (n int) {
	w.t.Helper()
	q := db.NewQueue(w.workerPool(2))
	for deadline := time.Now().Add(400 * time.Millisecond); n <= 10 && time.Now().Before(deadline); {
		s, err := q.Slot(context.Background(), one, 0)
		if err != nil {
			w.t.Fatalf("slot: %v", err)
		}
		if s.Given {
			n++
			deadline = time.Now().Add(400 * time.Millisecond)
		}
		time.Sleep(min(max(s.Wait, time.Millisecond), 20*time.Millisecond))
	}
	return n
}

func (w world) allPlacesFree() {
	w.t.Helper()
	if n := w.freePlaces(); n != 10 {
		w.t.Errorf("%d slots can be held at once (11: more than 10), want 10: no place kept, none too many", n)
	}
}

// Row 43: more than ten messages of one answer: a place kept would be missing.
func TestThePlaceIsFreeAfterEveryAnswer(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]http.HandlerFunc{
		"accepted":       accepted,
		"another answer": reply(200, `{}`),
		"400":            reply(400, `{}`),
		"409":            reply(409, `{}`),
		"422":            reply(422, `{}`),
		"429":            reply(429, `{}`),
		"500":            reply(500, `{}`),
		"503":            reply(503, `{}`),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 12)
			w.campaign(1, 12, one)
			d := open(t, answer)
			r := w.send(d.url)
			// A 429 stops its channel, so the wait is lifted here. The message is
			// due again at once: then there can be more than 12 outcomes.
			lift := func() {
				if name == "429" {
					w.exec("UPDATE send_slots SET blocked_at = DEFAULT, blocked_until = DEFAULT")
				}
			}
			r.until("12 outcomes", func() bool {
				lift()
				n := "SELECT count(*) FROM attempts WHERE outcome IS NOT NULL"
				if name == "429" {
					return w.text("SELECT ("+n+") >= 12") == "true"
				}
				return w.text(n) == "12"
			})
			r.stop()
			lift()
			w.allPlacesFree()
		})
	}
}

// Row 43: nothing was sent.
func TestThePlaceIsFreeWhenNothingWasSent(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"no permission":    "UPDATE people SET sms_permission = false",
		"lease over":       "UPDATE messages SET next_at = now() + interval '10 seconds'",
		"taken by another": "UPDATE messages SET attempt = 2, next_at = now() + interval '60 seconds'",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			held := w.holdSlots()
			d := open(t, accepted)
			r := w.send(d.url)
			r.until("taken", func() bool { return w.states() == "sending 1" })
			w.exec(change)
			held.Rollback(context.Background())
			r.until("the slot used", func() bool {
				return w.text("SELECT next_at > created FROM send_slots, (SELECT min(created_at) AS created FROM messages) m WHERE channel = 'sms'") == "true"
			})
			time.Sleep(300 * time.Millisecond)
			r.stop()
			if n := d.count(); n != 0 {
				t.Fatalf("%d requests", n)
			}
			w.allPlacesFree()
		})
	}
	t.Run("a late slot", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t, 1)
		w.campaign(1, 1, one)
		w.exec(`CREATE SEQUENCE checks;
			CREATE FUNCTION slow_once() RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER AS $$
			BEGIN
				IF nextval('public.checks') = 1 THEN PERFORM pg_sleep(0.5); END IF;
				RETURN true;
			END $$;
			ALTER TABLE people ENABLE ROW LEVEL SECURITY;
			CREATE POLICY slowly ON people TO campaign_worker USING (slow_once())`)
		d := open(t, accepted)
		r := w.send(d.url)
		r.until("sent", func() bool { return w.states() == "sent 1" })
		r.stop()
		w.allPlacesFree()
	})
	t.Run("the check fails", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t, 1)
		w.campaign(1, 1, one)
		w.exec(`REVOKE SELECT ON people FROM campaign_worker`)
		d := open(t, accepted)
		r := w.send(d.url)
		r.until("taken", func() bool { return w.states() == "sending 1" })
		time.Sleep(time.Second) // several failed checks, each after a slot
		w.exec(`GRANT SELECT ON people TO campaign_worker`)
		r.until("sent", func() bool { return w.states() == "sent 1" })
		r.stop()
		w.allPlacesFree()
	})
}

// provider that can be silent: it answers nothing, the probe neither, until it
// is heard again. It notes when it first answered a probe.
type silent struct {
	gate  chan struct{}
	heard func()
	mu    sync.Mutex
	probe time.Time
}

func silentProvider(t *testing.T, then http.Handler, quiet bool) (*silent, http.Handler) {
	t.Helper()
	s := &silent{gate: make(chan struct{})}
	s.heard = sync.OnceFunc(func() { close(s.gate) })
	t.Cleanup(s.heard)
	if !quiet {
		s.heard()
	}
	return s, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-s.gate:
		case <-r.Context().Done():
			return
		}
		then.ServeHTTP(w, r)
		if r.Method == "GET" && r.URL.Path == "/readyz" {
			s.mu.Lock()
			if s.probe.IsZero() {
				s.probe = time.Now()
			}
			s.mu.Unlock()
		}
	})
}

// waited checks that the first message after from left 1.1 s after the provider
// had answered a probe.
func (s *silent) waited(t *testing.T, d *door, from int) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.probe.IsZero() {
		t.Error("places were freed without an answer to GET /readyz")
		return
	}
	n := 0
	for _, a := range d.arrivals() {
		if a.method != "POST" {
			continue
		}
		if n++; n > from {
			if after := a.at.Sub(s.probe); after < 1100*time.Millisecond {
				t.Errorf("a message left %s after the provider answered, want 1.1 s or more", after)
			}
			return
		}
	}
}

func probeCount(d *door) (n int) {
	for _, a := range d.arrivals() {
		if a.method == "GET" && a.path == "/readyz" {
			n++
		}
	}
	return n
}

// lose makes the places that are held 11 s old, and says how many they were.
func (w world) lose() int64 {
	w.t.Helper()
	tag, err := w.owner.Exec(context.Background(), `UPDATE send_places
		SET held_until = clock_timestamp() - interval '1 second' WHERE held_until > '-infinity'`)
	if err != nil {
		w.t.Fatal(err)
	}
	return tag.RowsAffected()
}

// Row 44: no answer in time.
func TestAPlaceWithoutAnAnswerIsHeldUntilTheProviderAnswers(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 30)
	w.campaign(1, 30, one)
	h, _ := mock(t, nil)
	provider, answer := silentProvider(t, h, true)
	d := open(t, answer)
	r := start(t, w.workerPool(8), d.url, sending.Options{Timeout: 300 * time.Millisecond})

	r.until("10 requests", func() bool { return postCount(d) >= 10 })
	time.Sleep(1200 * time.Millisecond)
	if n := postCount(d); n != 10 {
		t.Fatalf("%d messages left while the provider answered none, want 10", n)
	}
	if n := w.lose(); n != 10 {
		t.Fatalf("%d places were held, want 10", n)
	}
	time.Sleep(1500 * time.Millisecond)
	if n := postCount(d); n != 10 {
		t.Fatalf("%d messages left: time alone freed a place", n)
	}
	if probeCount(d) == 0 {
		t.Error("the sender did not ask whether the provider answers again")
	}

	provider.heard()
	r.until("the other 20 sent", w.sent20)
	provider.waited(t, d, 10)
}

// sent20 says whether at least 20 messages are sent. More can be: the first 10
// are tried again after 2 to 3 s.
func (w world) sent20() bool {
	return w.text("SELECT count(*) >= 20 FROM messages WHERE state = 'sent'") == "true"
}

// Row 44: a worker that was killed holds all places.
func TestThePlacesOfADeadWorkerAreFreedAfterTheProviderAnswers(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 20)
	w.campaign(1, 20, one)
	if n := w.freePlaces(); n != 10 { // and they are never given back
		t.Fatalf("a worker could hold %d places (11: more than 10), want 10", n)
	}
	h, _ := mock(t, nil)
	provider, answer := silentProvider(t, h, false)
	d := open(t, answer)
	r := w.send(d.url)

	time.Sleep(time.Second)
	if n := postCount(d); n != 0 {
		t.Fatalf("%d messages left while a dead worker holds all places", n)
	}
	if n := w.lose(); n != 10 {
		t.Fatalf("%d places were held, want 10", n)
	}
	r.until("all sent", func() bool { return w.states() == "sent 20" })
	provider.waited(t, d, 0)
}

// A connection that ends without an answer says nothing about its request, which
// something on the way may still hold. As long as the provider is not ready, or
// cuts the question too, no more than the 10 places are used.
func TestAPlaceIsHeldAfterACutConnectionUntilTheProviderIsReady(t *testing.T) {
	t.Parallel()
	cut := func(w http.ResponseWriter, _ *http.Request) {
		if c, _, err := http.NewResponseController(w).Hijack(); err == nil {
			c.Close()
		}
	}
	for name, probe := range map[string]http.HandlerFunc{"not ready": reply(503, `{}`), "cut": cut} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 30)
			w.campaign(1, 30, one)
			var mu sync.Mutex
			var ready time.Time
			d := open(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				up := !ready.IsZero()
				mu.Unlock()
				switch {
				case up:
					accepted(w, r)
				case r.Method == "GET":
					probe(w, r)
				default:
					cut(w, r)
				}
			}))
			r := w.send(d.url)
			r.until("10 requests", func() bool { return postCount(d) >= 10 })
			time.Sleep(2500 * time.Millisecond) // two questions and the 1.1 s after them
			if n := postCount(d); n != 10 {
				t.Errorf("%d messages left while the provider was not ready, want 10", n)
			}
			if probeCount(d) == 0 {
				t.Error("nobody asked whether the provider is ready")
			}
			mu.Lock()
			ready = time.Now()
			mu.Unlock()
			r.until("the other 20 sent", w.sent20)
			for _, a := range d.arrivals() {
				if after := a.at.Sub(ready); a.method == "POST" && after > 0 && after < 1100*time.Millisecond {
					t.Fatalf("a message left %s after the provider was ready, want 1.1 s or more", after)
				}
			}
			// A question failed meanwhile: the cut requests may still arrive.
			if n := w.text("SELECT count(*) FROM send_places WHERE late_until > clock_timestamp()"); n != "10" {
				t.Errorf("%s places count as late after the provider was away, want 10", n)
			}
		})
	}
}

// One cut connection of a ready provider counts as late, until the retry is
// answered as a repeat: then the first request is known to have arrived.
func TestACutRequestOfAReadyProviderIsLateUntilItsRetryIsARepeat(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 30)
	w.campaign(1, 30, one)
	var mu sync.Mutex
	var cutBody string
	repeat := make(chan struct{})
	release := sync.OnceFunc(func() { close(repeat) })
	t.Cleanup(release)
	d := open(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body := string(peek(r))
		mu.Lock()
		first := r.Method == "POST" && cutBody == ""
		if first {
			cutBody = body
		}
		again := !first && body == cutBody
		mu.Unlock()
		if first {
			panic(http.ErrAbortHandler)
		}
		if again {
			<-repeat
			rw.Header().Set("Idempotent-Replayed", "true")
		}
		accepted(rw, r)
	}))
	r := w.send(d.url)
	r.until("one cut, 29 sent", func() bool { return w.states() == "sending 1, sent 29" })
	late := "SELECT count(*) FROM send_places WHERE late_until > clock_timestamp()"
	r.until("the cut place late", func() bool { return w.text(late) == "1" })
	release()
	r.until("all sent", func() bool { return w.states() == "sent 30" })
	if n := w.text(late); n != "0" {
		t.Errorf("%s places count as late after the retry was answered as a repeat, want 0", n)
	}
	r.stop()
}

// Many connections are cut at once though the provider says it is ready: more
// than its own drops, so something on the way may hold the requests.
func TestManyCutConnectionsAreLateThoughTheProviderIsReady(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 30)
	w.campaign(1, 30, one)
	var posted atomic.Int32
	d := open(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && posted.Add(1) <= 10 {
			panic(http.ErrAbortHandler)
		}
		accepted(w, r)
	}))
	r := w.send(d.url)
	r.until("10 cut, 20 sent", w.sent20)
	// The ten can fall into two looks, of which one may see up to four.
	if n := w.text("SELECT count(*) >= 6 FROM send_places WHERE late_until > clock_timestamp()"); n != "true" {
		t.Errorf("fewer than 6 places count as late after 10 connections were cut at once: %s",
			w.text("SELECT count(*) FROM send_places WHERE late_until > clock_timestamp()"))
	}
	r.stop()
}

// Few connections are cut, but the provider was away meanwhile: they count.
func TestFewCutConnectionsAreLateIfTheProviderWasAway(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 3)
	w.campaign(1, 3, one)
	var ready atomic.Bool
	d := open(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST":
			panic(http.ErrAbortHandler)
		case ready.Load():
			accepted(w, r)
		default:
			reply(503, `{}`)(w, r)
		}
	}))
	r := w.send(d.url)
	r.until("3 cut, and a question asked after them", func() bool { return postCount(d) == 3 && probeCount(d) >= 2 })
	ready.Store(true)
	r.until("the places free", func() bool {
		return w.text("SELECT count(*) FROM send_places WHERE held_until > '-infinity'") == "0"
	})
	if n := w.text("SELECT count(*) >= 3 FROM send_places WHERE late_until > clock_timestamp()"); n != "true" {
		t.Errorf("fewer than 3 places count as late: %s",
			w.text("SELECT count(*) FROM send_places WHERE late_until > clock_timestamp()"))
	}
	r.stop()
}
