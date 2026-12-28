package provider_test

import (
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

// faulty is a proxy between the provider and its database. At the n-th write of
// the provider after arm it cuts the connection or falls silent.
type faulty struct {
	mu      sync.Mutex
	conns   []net.Conn
	left    int // writes until the fault; 0: none planned
	silent  bool
	forward bool // whether that write still reaches the database
	hit     bool
}

func (p *faulty) arm(n int, silent, forward bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.left, p.silent, p.forward, p.hit = n, silent, forward, false
}

// close ends every connection, so that the database sees the provider gone.
func (p *faulty) close() (hit bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.conns {
		c.Close()
	}
	p.conns, p.left, p.silent = nil, 0, false
	return p.hit
}

func (p *faulty) serve(client net.Conn, target string) {
	server, err := net.Dial("tcp", target)
	if err != nil {
		client.Close()
		return
	}
	p.mu.Lock()
	p.conns = append(p.conns, client, server)
	p.mu.Unlock()
	mute := func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.hit && p.silent
	}
	go func() {
		buffer := make([]byte, 64<<10)
		for {
			n, err := server.Read(buffer)
			if n > 0 && !mute() {
				client.Write(buffer[:n])
			}
			if err != nil {
				if !mute() {
					client.Close()
				}
				return
			}
		}
	}()
	buffer := make([]byte, 64<<10)
	for {
		n, err := client.Read(buffer)
		if n > 0 {
			p.mu.Lock()
			pass, cut := !(p.hit && p.silent), false
			if p.left > 0 {
				if p.left--; p.left == 0 {
					p.hit, pass, cut = true, p.forward, !p.silent
				}
			}
			p.mu.Unlock()
			if pass {
				server.Write(buffer[:n])
			}
			if cut {
				// The database still reads what was forwarded; the answer is lost.
				client.Close()
				server.(*net.TCPConn).CloseWrite()
				go io.Copy(io.Discard, server)
				return
			}
		}
		if err != nil {
			if !mute() {
				server.Close()
			}
			return
		}
	}
}

// behind returns a provider whose way to the database goes through a proxy. The
// statements are sent with their text each time, one write for each.
func behind(t *testing.T, pool *pgxpool.Pool) (*faulty, string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &faulty{}
	config := pool.Config().ConnConfig
	target := net.JoinHostPort(config.Host, count(int(config.Port)))
	t.Cleanup(func() {
		listener.Close()
		p.close()
	})
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			go p.serve(client, target)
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

// Row 5.
func TestAConnectionToTheDatabaseLostAtAnyStatementLeavesOneRecord(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name            string
		silent, forward bool
	}{
		{"cut before it arrives", false, false},
		{"cut after it arrives", false, true},
		{"silent before it arrives", true, false},
		{"silent after it arrives", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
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
				p.arm(n, c.silent, c.forward)
				start := time.Now()
				first := send(t, base, sms("k"))
				took := time.Since(start)
				hit := p.close()
				if took > 5500*time.Millisecond {
					t.Errorf("write %d: answered after %v", n, took)
				}
				if first.status != http.StatusOK && first.status != http.StatusServiceUnavailable {
					t.Errorf("write %d: %+v, want 200 or 503", n, first)
				}
				// The database may still be at work on what it received.
				time.Sleep(50 * time.Millisecond)
				stored := len(records(t, pool)) - 1
				if first.status == 200 && stored != 1 {
					t.Errorf("write %d: accepted and %d records", n, stored)
				}
				again := send(t, direct, sms("k"))
				if again.status != 200 || (first.status == 200 && again != first) {
					t.Errorf("write %d: afterwards %+v, first %+v", n, again, first)
				}
				if got := len(records(t, pool)); got != 2 {
					t.Errorf("write %d: %d records, want 2", n, got)
				}
				if !hit {
					return // every write has had its turn
				}
			}
		})
	}
}
