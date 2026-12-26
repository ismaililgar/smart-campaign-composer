package httpapi_test

import (
	"context"
	"io"
	"net"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/httpapi"
)

// proxy stands between the pool and the real PostgreSQL, so that a test can
// take the database away and bring it back.
type proxy struct {
	listener net.Listener
	target   string

	mu    sync.Mutex
	state string // "up", "down" (refuses) or "silent" (accepts, never answers)
	conns []net.Conn
}

func (p *proxy) set(state string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.state = state
	for _, c := range p.conns {
		c.Close()
	}
	p.conns = nil
}

func (p *proxy) serve() {
	for {
		client, err := p.listener.Accept()
		if err != nil {
			return
		}
		p.mu.Lock()
		p.conns = append(p.conns, client)
		switch p.state {
		case "down":
			client.Close()
		case "up":
			server, err := net.Dial("tcp", p.target)
			if err != nil {
				client.Close()
				break
			}
			p.conns = append(p.conns, server)
			go func() { io.Copy(server, client); server.Close() }()
			go func() { io.Copy(client, server); client.Close() }()
		}
		p.mu.Unlock()
	}
}

func TestReadinessFollowsTheRealDatabase(t *testing.T) {
	config := dbtest.New(t).Config()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &proxy{
		listener: listener,
		target:   net.JoinHostPort(config.ConnConfig.Host, strconv.Itoa(int(config.ConnConfig.Port))),
		state:    "up",
	}
	go p.serve()
	t.Cleanup(func() { listener.Close(); p.set("down") })

	addr := listener.Addr().(*net.TCPAddr)
	config.ConnConfig.Host, config.ConnConfig.Port = "127.0.0.1", uint16(addr.Port)
	config.ConnConfig.Fallbacks = nil
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	handler := httpapi.New(db.NewStore(pool), static)

	for _, step := range []struct {
		state string
		want  int
	}{{"up", 200}, {"down", 503}, {"up", 200}, {"silent", 503}, {"up", 200}} {
		p.set(step.state)
		for path, want := range map[string]int{"/readyz": step.want, "/healthz": 200} {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
			if rec.Code != want {
				t.Fatalf("database %s: %s = %d, want %d", step.state, path, rec.Code, want)
			}
		}
	}
}
