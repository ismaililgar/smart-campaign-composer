package sending_test

// A cut request counts as late until it is known to have arrived. The tests of
// the limit and of the speed do not run beside others.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/sending"
)

const lateNow = "SELECT count(*) FROM send_places WHERE late_until > clock_timestamp()"

// holding is a network in front of the door that keeps the next requests it is
// told to, and passes them on together on release. A silent one says nothing to
// their sender, else it cuts the connection.
type holding struct {
	url      string
	door     *door
	silent   bool
	stayOpen bool // later requests of a held message get a 503
	cancels  bool // cancels pass, whatever is kept
	mu       sync.Mutex
	want     int
	all      bool // keeps every request, repeats too
	bodies   [][]byte
	keys     map[string]bool
	t        *testing.T
}

func hold(t *testing.T, d *door, h http.Handler) *holding {
	t.Helper()
	n := &holding{t: t, door: d, keys: map[string]bool{}}
	pass := d.noting(h)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			pass.ServeHTTP(w, r)
			return
		}
		if n.cancels && r.URL.Path != "/messages" {
			pass.ServeHTTP(w, r)
			return
		}
		body := peek(r)
		var m struct{ Key string }
		json.Unmarshal(body, &m)
		n.mu.Lock()
		keep := n.all || n.want > 0 && !n.keys[m.Key]
		if keep {
			n.want--
			n.keys[m.Key] = true
			n.bodies = append(n.bodies, body)
		}
		again := !keep && n.stayOpen && n.keys[m.Key]
		n.mu.Unlock()
		switch {
		case keep && n.silent:
			<-r.Context().Done()
		case keep:
			panic(http.ErrAbortHandler)
		case again:
			d.noting(reply(503, `{}`)).ServeHTTP(w, r)
		default:
			pass.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(server.Close)
	n.url = server.URL
	return n
}

// grab keeps the next count requests and waits until it has total of them.
func (n *holding) grab(r running, count, total int) {
	n.t.Helper()
	n.mu.Lock()
	n.want += count
	n.mu.Unlock()
	r.until("the requests held", func() bool {
		n.mu.Lock()
		defer n.mu.Unlock()
		return len(n.bodies) >= total
	})
}

func (n *holding) release() {
	var wg sync.WaitGroup
	for _, body := range n.bodies {
		wg.Go(func() {
			response, err := http.Post(n.door.url+"/messages", "application/json", bytes.NewReader(body))
			if err != nil {
				n.t.Errorf("pass on: %v", err)
				return
			}
			response.Body.Close()
		})
	}
	wg.Wait()
}

// within checks what arrived in any second, and that the provider refused none.
func within(t *testing.T, d *door, records *pgxpool.Pool) {
	t.Helper()
	n := most(posts(d)[one])
	t.Logf("most %d in a second", n)
	if n > 100 {
		t.Errorf("%d requests arrived in one second", n)
	}
	var refused int
	err := records.QueryRow(context.Background(), "SELECT count(*) FROM requests WHERE NOT passed").Scan(&refused)
	if err != nil || refused != 0 {
		t.Errorf("the provider refused %d (%v)", refused, err)
	}
}

// releaseWhileSending passes the held ones on while others are sent.
func (w world) releaseWhileSending(r running, n *holding) {
	w.t.Helper()
	if left := w.text("SELECT count(*) > 150 FROM messages WHERE state = 'queued'"); left != "true" {
		w.t.Fatal("too few messages are left to be sent: it proves nothing")
	}
	n.release()
	grows(w.t, r, n.door, 100)
}

func TestCutRequestsPassedOnTogetherStayWithinTheLimit(t *testing.T) {
	const each = 1200
	for _, c := range []struct {
		name          string
		count, rounds int
		pause         time.Duration
		older         bool // later than 60 s, the messages still open
	}{
		{"1 at a time", 1, 24, 300 * time.Millisecond, false},
		{"3 at a time", 3, 8, 650 * time.Millisecond, false},
		{"10 at a time", 10, 3, 2 * time.Second, false},
		{"3 at a time, after 61 s", 3, 8, 650 * time.Millisecond, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t, each)
			w.campaign(1, each, one)
			h, records := mock(t, nil)
			d := open(t, h)
			network := hold(t, d, h)
			network.stayOpen = c.older
			r := w.send(network.url)
			other := w.send(network.url)
			grows(t, r, d, 50)
			for i := range c.rounds {
				network.grab(r, c.count, (i+1)*c.count)
				time.Sleep(c.pause)
			}
			time.Sleep(1800 * time.Millisecond) // the places of the last are freed
			if c.older {
				w.exec("UPDATE send_places SET late_until = late_until - interval '61 seconds' WHERE late_until > '-infinity'")
				time.Sleep(1100 * time.Millisecond)
			}
			w.releaseWhileSending(r, network)
			r.stop()
			other.stop()
			within(t, d, records)
		})
	}
}

// jumpable gives the database a clock that can be jumped, and a worker pool that
// reads it.
func (w world) jumpable() func() *pgxpool.Pool {
	w.t.Helper()
	w.exec(`CREATE SCHEMA moved;
		CREATE TABLE moved.ahead (by interval);
		INSERT INTO moved.ahead VALUES ('0');
		CREATE FUNCTION moved.clock_timestamp() RETURNS timestamptz LANGUAGE sql VOLATILE
			AS 'SELECT pg_catalog.clock_timestamp() + (SELECT by FROM moved.ahead)';
		CREATE FUNCTION moved.now() RETURNS timestamptz LANGUAGE sql STABLE
			AS 'SELECT pg_catalog.now() + (SELECT by FROM moved.ahead)';
		GRANT USAGE ON SCHEMA moved TO PUBLIC;
		GRANT SELECT ON moved.ahead TO PUBLIC`)
	return func() *pgxpool.Pool {
		config := w.workerPool(8).Config()
		config.ConnConfig.RuntimeParams["search_path"] = "moved, pg_catalog, public"
		pool, err := pgxpool.NewWithConfig(context.Background(), config)
		if err != nil {
			w.t.Fatal(err)
		}
		w.t.Cleanup(pool.Close)
		return pool
	}
}

// Requests are given up, the database clock jumps 5 min ahead, then they arrive.
// Killed: the first sender dies with its requests on the way, nothing written.
func TestRequestsGivenUpThatArriveAfterAJumpStayWithinTheLimit(t *testing.T) {
	const each = 1600
	for name, killed := range map[string]bool{"both live": false, "one is killed": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, each)
			w.campaign(1, each, one)
			pool := w.jumpable()
			h, records := mock(t, nil)
			d := open(t, h)
			network := hold(t, d, h)
			network.silent = true
			o := sending.Options{Timeout: time.Second}
			dies := pool()
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			done := make(chan struct{})
			first := running{t, cancel, done}
			go func() {
				defer close(done)
				sending.New(db.NewQueue(dies), network.url, o).Run(ctx)
			}()
			grows(t, first, d, 50)
			network.grab(first, 10, 10)
			if killed {
				go dies.Close() // from here on it can write nothing
				time.Sleep(50 * time.Millisecond)
				cancel()
			} else {
				t.Cleanup(first.stop)
			}
			r := start(t, pool(), network.url, o)
			total := 10
			for round := range 3 {
				if round > 0 {
					total += 8
					network.grab(r, 8, total)
				}
				time.Sleep(1300 * time.Millisecond) // given up
				// As if those places had been held for 11 s.
				w.exec(`UPDATE send_places SET held_until = clock_timestamp() - interval '1 second'
					WHERE held_until > '-infinity' AND held_until < clock_timestamp() + interval '10 seconds'`)
				r.until("their places late", func() bool { return w.text("SELECT ("+lateNow+") >= $1::int", total) == "true" })
			}
			w.exec("UPDATE moved.ahead SET by = interval '5 minutes'")
			time.Sleep(time.Second)
			w.releaseWhileSending(r, network)
			r.stop()
			if !killed {
				first.stop()
			}
			within(t, d, records)
		})
	}
}

// The first requests of one message are cut, and the next is answered so.
func TestAnAnswerThatIsARepeatEndsOneLatePlace(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		cuts   int
		header string // "-": none
		status int
		late   string
	}{
		"true":                 {1, "true", 200, "0"},
		"true, refused":        {1, "true", 422, "0"},
		"true, unavailable":    {1, "true", 503, "0"},
		"true, limited":        {1, "true", 429, "0"},
		"true, after two cuts": {2, "true", 200, "1"},
		"no header":            {1, "-", 200, "1"},
		"false":                {1, "false", 200, "1"},
		"1":                    {1, "1", 200, "1"},
		"empty":                {1, "", 200, "1"},
		"TRUE":                 {1, "TRUE", 200, "1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			var requests atomic.Int32
			gate := make(chan struct{}, 1)
			d := open(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				n := int(requests.Load())
				if r.Method == "POST" {
					n = int(requests.Add(1))
				}
				switch {
				case r.Method != "POST":
					accepted(rw, r)
				case n <= c.cuts:
					panic(http.ErrAbortHandler)
				case n == c.cuts+1:
					<-gate
					if c.header != "-" {
						rw.Header().Set("Idempotent-Replayed", c.header)
					}
					reply(c.status, `{"state":"accepted","id":1}`)(rw, r)
				default:
					reply(503, `{}`)(rw, r)
				}
			}))
			t.Cleanup(func() { close(gate) })
			r := w.send(d.url)
			for cut := 1; cut <= c.cuts; cut++ {
				r.until("the cut place late", func() bool { return w.text("SELECT ("+lateNow+") >= $1::int", cut) == "true" })
				w.exec("UPDATE messages SET next_at = now() WHERE waiting")
			}
			r.until("the next request", func() bool { return postCount(d) == c.cuts+1 })
			gate <- struct{}{}
			r.until("its result", func() bool {
				return w.text("SELECT count(*) FROM attempts WHERE number = $1 AND ended_at IS NOT NULL", c.cuts+1) == "1"
			})
			if n := w.text(lateNow); n != c.late {
				t.Errorf("%s places late after the answer, want %s", n, c.late)
			}
			r.stop()
		})
	}
}

// The request is cut; then the permission goes, and the provider is told to
// cancel the key.
func TestACancelThatFindsARecordEndsTheLatePlace(t *testing.T) {
	t.Parallel()
	for state, c := range map[string]struct{ late, message string }{
		"accepted":  {"0", "sent 1"},
		"refused":   {"0", "failed 1"},
		"cancelled": {"1", "skipped 1"},
	} {
		t.Run(state, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			d := open(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/readyz":
					accepted(rw, r)
				case r.URL.Path == "/messages":
					panic(http.ErrAbortHandler)
				default:
					reply(200, `{"state":"`+state+`"}`)(rw, r)
				}
			}))
			r := w.send(d.url)
			r.until("the cut place late", func() bool { return w.text(lateNow) == "1" })
			w.exec("UPDATE people SET sms_permission = false")
			w.age(2 * time.Minute)
			r.until("the end", func() bool { return w.states() == c.message })
			if n := w.text(lateNow); n != c.late {
				t.Errorf("%s places late after a cancel answered %s, want %s", n, state, c.late)
			}
			r.stop()
		})
	}
}

// Every request is cut, more of them than there are places: sending goes on
// when the 60 s of a place are over, though its message is still open, with one
// request at a time.
func TestSendingGoesOnWhileEveryRequestIsCut(t *testing.T) {
	w := newWorld(t, 300)
	w.campaign(1, 300, one)
	w.exec("DELETE FROM send_places WHERE channel = 'sms' AND place > 20")
	d := open(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			panic(http.ErrAbortHandler)
		}
		accepted(rw, r)
	}))
	r := w.send(d.url)
	r.until("20 cut", func() bool { return postCount(d) >= 20 })
	time.Sleep(2 * time.Second)
	if n := postCount(d); n != 20 {
		t.Fatalf("%d requests with 20 places, want 20: every cut one is late", n)
	}
	for _, want := range []int{21, 22} {
		w.exec("UPDATE send_places SET late_until = late_until - interval '61 seconds' WHERE late_until > '-infinity'")
		r.until("a further request", func() bool { return postCount(d) >= want })
		time.Sleep(3 * time.Second)
		if n := postCount(d); n != want {
			t.Fatalf("%d requests 3 s after the 60 s, want %d", n, want)
		}
	}
	if n := most(posts(d)[one]); n > 100 {
		t.Errorf("%d requests arrived in one second", n)
	}
	r.stop()
}

// Every request is cut and kept by the network, the messages stay open, and
// minute after minute passes. Then the network is well again and passes all of
// them on together.
func TestRequestsKeptForMinutesStayWithinTheLimitWhenTheyArrive(t *testing.T) {
	const each = 2000
	const older = "UPDATE send_places SET late_until = late_until - interval '61 seconds' WHERE late_until > '-infinity'"
	w := newWorld(t, each)
	w.campaign(1, each, one)
	h, records := mock(t, nil)
	d := open(t, h)
	network := hold(t, d, h)
	network.all = true
	r := w.send(network.url)
	r.until("all places late", func() bool { return w.text(lateNow) == "60" })
	for range 5 {
		w.exec(older)
		time.Sleep(2500 * time.Millisecond) // what was sent after it is late too
	}
	network.mu.Lock()
	network.all = false
	kept := len(network.bodies)
	network.mu.Unlock()
	t.Logf("%d requests kept", kept)
	w.exec(older)
	grows(t, r, d, 10) // sending goes on
	network.release()
	released := time.Now()
	// Once the second of the kept ones is over, the 60 s of the late places pass
	// and the leases of what is decided.
	pass := func() {
		w.exec(older)
		w.exec(`UPDATE messages SET next_at = next_at - interval '61 seconds'
			WHERE state NOT IN ('queued', 'sending') AND next_at > steady_now()`)
	}
	for {
		if time.Since(released) > time.Second {
			pass()
		}
		last := 0
		for _, at := range posts(d)[one] {
			if time.Since(at) < time.Second {
				last++
			}
		}
		// A second that begins after all of the kept ones have arrived.
		if time.Since(released) > time.Second && last >= 70 {
			break
		}
		if time.Since(released) > 10*time.Second {
			t.Errorf("%d requests in the last second, 10 s after the release: want 70", last)
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	r.stop()
	within(t, d, records)
}

// The network keeps every message and lets the cancels pass. One campaign after
// another is stopped, minute after minute passes, and then all that was kept
// arrives while another campaign is being sent.
func TestRequestsKeptWhileCampaignsAreStoppedStayWithinTheLimitWhenTheyArrive(t *testing.T) {
	const stopped, size, rest = 2, 90, 2000
	w := newWorld(t, rest)
	for range stopped {
		w.campaign(1, size, one)
	}
	w.campaign(1, rest, one)
	h, records := mock(t, nil)
	d := open(t, h)
	network := hold(t, d, h)
	network.all, network.cancels = true, true
	r := w.send(network.url)
	// A minute of the late places and of the leases of what is decided.
	older := func() {
		w.exec("UPDATE send_places SET late_until = late_until - interval '61 seconds' WHERE late_until > '-infinity'")
	}
	pass := func() {
		older()
		w.exec(`UPDATE messages SET next_at = next_at - interval '61 seconds'
			WHERE state NOT IN ('queued', 'sending') AND next_at > steady_now()`)
	}
	minutes := func() {
		for range 3 {
			pass()
			time.Sleep(2500 * time.Millisecond)
		}
	}
	r.until("all places late", func() bool { return w.text(lateNow) == "60" })
	for campaign := 1; campaign <= stopped; campaign++ {
		if campaign > 1 {
			minutes()
		}
		w.stop(int64(campaign))
		// Not r.until: the cancels take slots too, which may be a second apart.
		for end := time.Now().Add(90 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			pass()
			if w.text("SELECT count(*) FROM messages WHERE campaign_id = $1 AND state IN ('queued', 'sending')", campaign) == "0" {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("campaign %d is not all cancelled: %s", campaign, w.statesOf(campaign))
			}
		}
	}
	minutes()
	time.Sleep(2 * time.Second)
	network.mu.Lock()
	network.all = false
	kept := len(network.bodies)
	network.mu.Unlock()
	t.Logf("%d requests kept", kept)
	time.Sleep(3 * time.Second) // until the places of the last cut ones are late
	older()
	grows(t, r, d, 3) // sending goes on
	network.release()
	time.Sleep(3 * time.Second)
	r.stop()

	var messages []time.Time
	for _, a := range d.arrivals() {
		if a.path == "/messages" {
			messages = append(messages, a.at)
		}
	}
	if n := most(messages); n > 100 {
		t.Errorf("%d requests of messages arrived in one second", n)
	} else {
		t.Logf("most %d in a second", n)
	}
	keys := w.text(`SELECT string_agg(c.send_key || ':' || m.person_id || ':' || m.channel, ',')
		FROM messages m JOIN campaigns c ON c.id = m.campaign_id WHERE m.state = 'cancelled'`)
	if keys == "" {
		t.Fatal("no message was cancelled: it proves nothing")
	}
	var delivered int
	err := records.QueryRow(context.Background(), `SELECT count(*) FROM messages
		WHERE state = 'accepted' AND key = ANY (string_to_array($1, ','))`, keys).Scan(&delivered)
	if err != nil || delivered != 0 {
		t.Errorf("%d cancelled messages were delivered (%v)", delivered, err)
	}
}

// 1% of the connections are cut after the request arrived. Each retry is told
// that it repeats, so no late place stays and the speed with it.
func TestWith1PercentOfTheConnectionsCutSendingKeepsItsSpeed(t *testing.T) {
	const each = 900
	w := newWorld(t, each)
	w.campaign(1, each, bothChannels...)
	h, records := mock(t, nil)
	var requests, cuts atomic.Int32
	drop := lost(h)
	d := open(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && requests.Add(1)%100 == 50 {
			cuts.Add(1)
			drop(rw, r)
			return
		}
		h.ServeHTTP(rw, r)
	}))
	r := w.send(d.url)
	for deadline := time.Now().Add(25 * time.Second); w.states() != "sent 1800"; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("after 25 s: %s", w.states())
		}
	}
	if n := w.text(lateNow); n != "0" || cuts.Load() < 16 {
		t.Errorf("%s places late after %d cuts and their retries, want 0 after 16 or more", n, cuts.Load())
	}
	r.stop()
	first := map[string][]time.Time{}
	seen := map[string]bool{}
	for _, a := range d.arrivals() {
		if a.method == "POST" && !seen[a.Key] {
			seen[a.Key] = true
			first[a.Channel] = append(first[a.Channel], a.at)
		}
	}
	for _, channel := range bothChannels {
		at := first[channel]
		slices.SortFunc(at, time.Time.Compare)
		speed := float64(len(at)-1) / at[len(at)-1].Sub(at[0]).Seconds()
		t.Logf("%s: %.0f a second", channel, speed)
		// 83 are possible. How near a machine comes to it depends on the machine;
		// what a late place would cost is checked above without a clock.
		if speed < 60 {
			t.Errorf("%s: %.0f messages a second, want 60 or more", channel, speed)
		}
	}
	within(t, d, records)
}
