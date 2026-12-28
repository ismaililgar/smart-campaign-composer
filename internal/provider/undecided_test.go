package provider_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/provider"
)

// A request answered 503 is decided: nothing of it is stored afterwards, and
// until then the provider does not tell the state of its key.

// onlyWarm says that nothing but the message "warm" is stored and that the
// state query knows no "k".
func onlyWarm(t *testing.T, pool *pgxpool.Pool, direct string, write int) {
	t.Helper()
	if got := records(t, pool); len(got) != 1 {
		t.Errorf("write %d: stored after the 503: %q", write, got)
	}
	if a := state(t, direct, "k"); a.status != http.StatusNotFound {
		t.Errorf("write %d: the state of the key: %+v, want 404", write, a)
	}
}

// The write arrives, the database is slow to act on it, and nothing comes back
// to the provider or reaches the database from it any more.
func TestAWriteOfASilentProviderIsNotStoredAfterThe503(t *testing.T) {
	t.Parallel()
	for n := 1; ; n++ {
		if n > 12 {
			t.Fatal("more writes than expected")
		}
		pool := database(t)
		p, base := behind(t, pool)
		direct := serving(t, pool, provider.Options{})
		if a := send(t, base, sms("warm")); a.status != 200 {
			t.Fatalf("before the fault: %+v", a)
		}
		release := held(t, pool)
		p.arm(n, true, true)
		start := time.Now()
		a := send(t, base, sms("k"))
		if a.status != http.StatusServiceUnavailable {
			t.Errorf("write %d: %+v, want 503", n, a)
		}
		// The database is slow for longer than a request may take.
		time.Sleep(time.Until(start.Add(6 * time.Second)))
		release()
		time.Sleep(500 * time.Millisecond)
		onlyWarm(t, pool, direct, n)
		if !p.close() {
			return // every write has had its turn
		}
	}
}

// keeping is a proxy between the provider and its database that keeps the n-th
// write of the provider after arm, to be delivered later. Nothing the provider
// sends afterwards arrives, not even that it gave up.
type keeping struct {
	mu      sync.Mutex
	left    int // writes until the one that is kept
	hit     bool
	deliver func()
}

func (p *keeping) arm(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.left = n
}

func (p *keeping) forward(server net.Conn, data []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.hit {
		return
	}
	if p.left > 0 {
		if p.left--; p.left == 0 {
			p.hit, p.deliver = true, func() { server.Write(data) }
			return
		}
	}
	server.Write(data)
}

// late delivers the kept write and says whether there was one.
func (p *keeping) late() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.hit {
		p.deliver() // fails if the database has closed the connection
	}
	return p.hit
}

// keptBack returns a provider whose way to the database goes through keeping.
func keptBack(t *testing.T, pool *pgxpool.Pool) (*keeping, string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &keeping{}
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
			}()
			go func() {
				buffer := make([]byte, 64<<10)
				for {
					n, err := client.Read(buffer)
					if n > 0 {
						p.forward(server, slices.Clone(buffer[:n]))
					}
					if err != nil {
						return // the way to the database stays open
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

func TestAWriteThatArrivesAfterThe503StoresNothing(t *testing.T) {
	t.Parallel()
	for n := 1; ; n++ {
		if n > 12 {
			t.Fatal("more writes than expected")
		}
		pool := database(t)
		p, base := keptBack(t, pool)
		direct := serving(t, pool, provider.Options{})
		if a := send(t, base, sms("warm")); a.status != 200 {
			t.Fatalf("before the fault: %+v", a)
		}
		p.arm(n)
		a := send(t, base, sms("k"))
		if !p.late() {
			return // every write has had its turn
		}
		if a.status != http.StatusServiceUnavailable {
			t.Errorf("write %d: %+v, want 503", n, a)
		}
		time.Sleep(500 * time.Millisecond)
		onlyWarm(t, pool, direct, n)
	}
}

func TestTheStateOfAKeyIsToldWhenItsRequestIsDecided(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	release := held(t, pool)
	sent, asked := make(chan answer, 1), make(chan answer, 1)
	go func() {
		a, _ := exchange("POST", base+"/messages", text(sms("k")))
		sent <- a
	}()
	time.Sleep(500 * time.Millisecond)
	go func() {
		a, _ := exchange("GET", base+"/messages/k", "")
		asked <- a
	}()
	time.Sleep(time.Second)
	release()
	if a := <-sent; a.status != 200 {
		t.Errorf("the request: %+v", a)
	}
	if a := <-asked; a.status != 200 || a.State != "accepted" {
		t.Errorf("the state asked meanwhile: %+v, want 200 accepted", a)
	}
}

// The key is held as a request holds it, for longer than the state query may
// take.
func TestTheStateOfAKeyUndecidedTooLongIsNotTold(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	holder, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback(ctx)
	if _, err := holder.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", "k"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	a := state(t, base, "k")
	if took := time.Since(start); a.status != http.StatusServiceUnavailable || took > 5500*time.Millisecond {
		t.Errorf("%+v after %v, want 503 within 5 s", a, took)
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if a := state(t, base, "k"); a.status != http.StatusNotFound {
		t.Errorf("after the release: %+v, want 404", a)
	}
}

// A provider knows nothing of the requests of another one, and of one that has
// ended: there the database has to say that the key is undecided.
func TestTheStateAskedAtAnotherProviderIsToldWhenTheRequestIsDecided(t *testing.T) {
	t.Parallel()
	pool := database(t)
	a := serving(t, pool, provider.Options{})
	b := serving(t, pool, provider.Options{})

	release := held(t, pool)
	sent := later(a, "k")
	time.Sleep(500 * time.Millisecond)
	state := asked(b, "k")
	time.Sleep(time.Second)
	release()
	if got := <-sent; got.status != 200 {
		t.Errorf("the request: %+v", got)
	}
	if got := <-state; got.status != 200 || got.State != "accepted" {
		t.Errorf("the state asked at the other provider: %+v, want 200 accepted", got)
	}
}
