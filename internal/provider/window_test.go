package provider_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/provider"
)

// The limit holds for the messages that are delivered, also when the clock of
// the database or the time of a commit says otherwise. These are tests of the
// limit and do not run beside each other.

// running is the clock of the server, ahead by what the table says.
const running = `SELECT pg_catalog.clock_timestamp() + ahead FROM public.clock`

// Row 8.
func TestAClockSetForwardDoesNotLetASecond100Through(t *testing.T) {
	pool := database(t)
	base := clocked(t, pool, running)

	start := time.Now()
	if got := burst(t, []string{base}, of("sms", "a", 100)); got[200] != 100 {
		t.Fatalf("100 before: %v", got)
	}
	run(t, pool, "UPDATE clock SET ahead = '2 seconds'")
	got := burst(t, []string{base}, of("sms", "b", 100))
	if took := time.Since(start); got[429] != 100 {
		t.Errorf("100 more after the clock was set 2 s forward: %v after %v, want all refused", got, took)
	}
	time.Sleep(1100 * time.Millisecond)
	if got := burst(t, []string{base}, of("sms", "c", 100)); got[200] != 100 {
		t.Errorf("1.1 s later: %v, want 100 accepted", got)
	}
}

// slowCommits makes the commit of a message whose key starts with "slow" take
// 2 s.
func slowCommits(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	run(t, pool, `CREATE FUNCTION slow() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN IF NEW.key LIKE 'slow%' THEN PERFORM pg_sleep(2); END IF; RETURN NULL; END $$`)
	run(t, pool, `CREATE CONSTRAINT TRIGGER slow AFTER INSERT ON messages
		DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION slow()`)
}

// visible watches the messages of sms until the returned function is called,
// which says how many at most became visible within 990 ms.
func visible(t *testing.T, pool *pgxpool.Pool) (most func() int) {
	t.Helper()
	type sample struct {
		at time.Time
		n  int
	}
	var samples []sample
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			var s sample
			err := pool.QueryRow(context.Background(), "SELECT clock_timestamp(), count(*) FROM messages WHERE channel = 'sms'").
				Scan(&s.at, &s.n)
			if err != nil {
				t.Errorf("watch: %v", err)
				return
			}
			samples = append(samples, s)
			select {
			case <-stop:
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
	}()
	return func() (most int) {
		close(stop)
		<-done
		for i, from := range samples {
			for _, to := range samples[i:] {
				if to.at.Sub(from.at) <= 990*time.Millisecond {
					most = max(most, to.n-from.n)
				}
			}
		}
		return most
	}
}

// Rows 8, 14. A message is delivered when its commit ends, which may be long
// after it was judged.
func TestASlowCommitDoesNotLetMoreThan100Through(t *testing.T) {
	for _, slow := range []int{1, 3} {
		t.Run(count(slow)+" slow", func(t *testing.T) {
			pool := database(t)
			slowCommits(t, pool)
			own := reopened(t, pool, func(c *pgxpool.Config) { c.MaxConns = 40 })
			server := httptest.NewServer(provider.New(own, provider.Options{}))
			t.Cleanup(server.Close)

			most := visible(t, pool)
			var wg sync.WaitGroup
			var mu sync.Mutex
			accepted := 0
			for i := range slow {
				wg.Go(func() {
					a, err := exchange("POST", server.URL+"/messages", text(sms("slow "+count(i))))
					if err != nil {
						t.Error(err)
					}
					mu.Lock()
					defer mu.Unlock()
					if a.status == 200 {
						accepted++
					}
				})
				time.Sleep(30 * time.Millisecond)
			}
			// Bursts queued behind the slow commits, and after them.
			for round := range slow*4 + 4 {
				got := burst(t, []string{server.URL}, of("sms", "burst "+count(round), 60))
				mu.Lock()
				accepted += got[200]
				mu.Unlock()
				time.Sleep(200 * time.Millisecond)
			}
			wg.Wait()
			if n := most(); n > 100 {
				t.Errorf("%d messages became visible within one second", n)
			}
			if accepted < 100 {
				t.Errorf("%d accepted in all, want at least 100", accepted)
			}
		})
	}
}

// ownClock gives the database a clock that running reads, for every connection
// opened from now on.
func ownClock(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	clocked(t, pool, running)
	run(t, pool, "ALTER DATABASE "+pool.Config().ConnConfig.Database+" SET search_path = public, pg_catalog")
}

// losing is a proxy between the provider and its database that loses the answer
// to the n-th write of the provider after arm: the provider sees its connection
// end, and the write arrives. Nothing it sends afterwards arrives: a connection
// it opens then, to cancel, is closed.
type losing struct {
	mu   sync.Mutex
	left int // writes until the one whose answer is lost
	hit  bool
}

func (p *losing) arm(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.left, p.hit = n, false
}

func (p *losing) forward(client, server net.Conn, data []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.hit {
		client.Close()
		return
	}
	if p.left > 0 {
		if p.left--; p.left == 0 {
			p.hit = true
			client.Close() // before the database can answer
		}
	}
	server.Write(data)
	if p.hit {
		// As a provider that is gone: the database ends when it has done the
		// write, so that the lost connections do not add up.
		server.(*net.TCPConn).CloseWrite()
	}
}

// loses returns a provider whose way to the database goes through losing.
func loses(t *testing.T, pool *pgxpool.Pool) (*losing, string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &losing{}
	config := pool.Config().ConnConfig
	target := net.JoinHostPort(config.Host, count(int(config.Port)))
	var conns []net.Conn
	var mu sync.Mutex
	t.Cleanup(func() {
		listener.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			c.Close()
		}
	})
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", target)
			if err != nil {
				client.Close()
				continue
			}
			mu.Lock()
			conns = append(conns, client, server)
			mu.Unlock()
			go func() {
				io.Copy(client, server)
				client.Close()
				io.Copy(io.Discard, server) // the database is not stopped
			}()
			go func() {
				buffer := make([]byte, 64<<10)
				for {
					n, err := client.Read(buffer)
					if n > 0 {
						p.forward(client, server, buffer[:n])
					}
					if err != nil {
						return
					}
				}
			}()
		}
	}()
	own := reopened(t, pool, func(c *pgxpool.Config) {
		address := listener.Addr().(*net.TCPAddr)
		c.ConnConfig.Host, c.ConnConfig.Port, c.ConnConfig.Fallbacks = "127.0.0.1", uint16(address.Port), nil
		c.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
		c.MaxConns = 1
	})
	server := httptest.NewServer(provider.New(own, provider.Options{}))
	t.Cleanup(server.Close)
	return p, server.URL
}

// loseAnswer sends m and loses the answer to the n-th write. It says whether
// the message was stored although the provider answered 503.
func loseAnswer(t *testing.T, pool *pgxpool.Pool, p *losing, base string, n int, m provider.Message) bool {
	t.Helper()
	before := len(records(t, pool))
	p.arm(n)
	a := send(t, base, m)
	// The database may still be at work on what it received.
	// A slow one stores the message later than any fixed wait, so it is looked
	// for until it is there, or for 2 s.
	for start := time.Now(); len(records(t, pool)) == before && time.Since(start) < 2*time.Second; {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	return a.status == http.StatusServiceUnavailable && len(records(t, pool)) == before+1
}

// attempts is how often a test asks again when the machine was too slow to ask
// within the second it is about. Such an answer says nothing about the limit.
const attempts = 5

// Row 8. A message whose answer from the database was lost may have been
// delivered, so it counts.
func TestAMessageWhoseAnswerWasLostCountsForTheLimit(t *testing.T) {
	cases := 0
	for n := 1; n <= 2; n++ {
		stored, inTime := false, false
		for try := 1; try <= attempts && !inTime; try++ {
			pool := database(t)
			ownClock(t, pool)
			p, base := loses(t, pool)
			start := time.Now()
			if got := burst(t, []string{base}, of("sms", "a", 99)); got[200] != 99 {
				t.Fatalf("99 before: %v", got)
			}
			if !loseAnswer(t, pool, p, base, n, sms("lost")) {
				if !stored {
					break // this write stores nothing
				}
				continue
			}
			stored = true
			run(t, pool, "UPDATE clock SET ahead = '2 seconds'")
			p.arm(0)
			a := send(t, base, sms("next"))
			took := time.Since(start)
			if a.status == http.StatusOK && took >= time.Second {
				t.Logf("write %d, try %d: asked too late to tell: %v", n, try, took)
				continue
			}
			inTime = true
			if a.status != http.StatusTooManyRequests {
				t.Errorf("write %d: after 99 and one lost: %+v after %v, want 429", n, a, took)
			}
		}
		if stored {
			cases++
			if !inTime {
				t.Errorf("write %d: asked too late to tell, %d times", n, attempts)
			}
		}
	}
	if cases == 0 {
		t.Fatal("no lost answer left a stored message")
	}
}

// Row 8. Not one of them is known to the provider to have been delivered.
func TestAfter100LostAnswersTheChannelIsShutForASecond(t *testing.T) {
	pool := database(t)
	ownClock(t, pool)
	p, base := loses(t, pool)
	// A question opens the connection again, and does not count for the limit.
	reconnect := func() {
		p.arm(0)
		state(t, base, "none")
	}

	judging := 0 // the write after which a lost answer leaves a message
	for n := 1; n <= 2 && judging == 0; n++ {
		reconnect()
		if loseAnswer(t, pool, p, base, n, sms("lost "+count(100*n))) {
			judging = n
		}
	}
	if judging == 0 {
		t.Fatal("no lost answer left a stored message")
	}
	for i := 1; i < 100; i++ {
		reconnect()
		if !loseAnswer(t, pool, p, base, judging, sms("lost "+count(i))) {
			t.Fatalf("message %d was not stored", i)
		}
	}

	run(t, pool, "UPDATE clock SET ahead = '2 seconds'")
	reconnect()
	if a := send(t, base, sms("next")); a.status != http.StatusTooManyRequests {
		t.Errorf("after 100 lost answers: %+v, want 429", a)
	}
	time.Sleep(1100 * time.Millisecond)
	if a := send(t, base, sms("later")); a.status != http.StatusOK {
		t.Errorf("1.1 s later: %+v, want 200", a)
	}
}

// Row 8. With the clock of the database set forward only the process's own
// second holds, and it is a whole one.
func TestTheSecondOfTheProcessIsAWholeOne(t *testing.T) {
	for try := 1; try <= attempts; try++ {
		pool := database(t)
		base := clocked(t, pool, running)

		start := time.Now() // before any of the 100 is committed
		if got := burst(t, []string{base}, of("sms", "a", 100)); got[200] != 100 {
			t.Fatalf("100 before: %v", got)
		}
		run(t, pool, "UPDATE clock SET ahead = '2 seconds'")
		time.Sleep(time.Until(start.Add(960 * time.Millisecond)))
		a := send(t, base, sms("early"))
		if took := time.Since(start); took >= time.Second {
			t.Logf("try %d: asked too late to tell: %v", try, took)
			continue
		}
		if a.status != http.StatusTooManyRequests {
			t.Errorf("less than 1 s after the first of 100: %+v, want 429", a)
		}
		return
	}
	t.Fatalf("asked too late to tell, %d times", attempts)
}
