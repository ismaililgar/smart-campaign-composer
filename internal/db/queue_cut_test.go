package db_test

// The connection of a worker is cut at each statement it sends.

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
)

// cutter is a proxy that cuts the connection at the n-th write of the worker
// after arm, after that write reached the database or before.
type cutter struct {
	mu      sync.Mutex
	left    int
	forward bool
	hit     bool
}

func (c *cutter) serve(client net.Conn, target string) {
	server, err := net.Dial("tcp", target)
	if err != nil {
		client.Close()
		return
	}
	defer server.Close()
	defer client.Close()
	var mute atomic.Bool // the answers of this connection no longer arrive
	go func() {
		// The worker waits for the database to close: close its side when it does.
		defer client.Close()
		buffer := make([]byte, 64<<10)
		for {
			n, err := server.Read(buffer)
			if n > 0 && !mute.Load() {
				client.Write(buffer[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	buffer := make([]byte, 64<<10)
	for {
		n, err := client.Read(buffer)
		if err != nil {
			return
		}
		c.mu.Lock()
		cut := false
		if c.left > 0 {
			c.left--
			cut = c.left == 0
			c.hit = c.hit || cut
		}
		forward := !cut || c.forward
		c.mu.Unlock()
		mute.Store(cut) // before the database can answer
		if forward {
			server.Write(buffer[:n])
		}
		if cut {
			return
		}
	}
}

func (c *cutter) arm(n int, forward bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.left, c.forward = n, forward
}

func (c *cutter) wasHit() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hit
}

// cutting is the queue of a worker behind a cutter, connected and not yet armed.
func cutting(t *testing.T, pool *pgxpool.Pool) (*cutter, *db.Queue, func()) {
	t.Helper()
	config := asWorker(t, pool).Config()
	target := net.JoinHostPort(config.ConnConfig.Host, strconv.Itoa(int(config.ConnConfig.Port)))
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	c := &cutter{}
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			go c.serve(client, target)
		}
	}()
	address := listener.Addr().(*net.TCPAddr)
	config.ConnConfig.Host, config.ConnConfig.Port = "127.0.0.1", uint16(address.Port)
	config.ConnConfig.RuntimeParams["application_name"] = "cut"
	own, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(own.Close)
	if err := own.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	// gone waits until the database has ended what it was sent.
	gone := func() {
		own.Close()
		for deadline := time.Now().Add(5 * time.Second); queryInt(t, pool, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND application_name = 'cut'`) != 0; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("the database still holds the connection")
			}
		}
	}
	return c, db.NewQueue(own), gone
}

// cutEverywhere runs step with a cut at its first write, then at its second, and
// so on until it gets through without one.
func cutEverywhere(t *testing.T, step func(t *testing.T, n int, forward bool) (hit bool)) {
	for _, forward := range []bool{false, true} {
		for n := 1; ; n++ {
			hit := false
			t.Run(fmt.Sprintf("write %d, reaches the database: %t", n, forward), func(t *testing.T) {
				hit = step(t, n, forward)
			})
			if !hit || n == 20 {
				break
			}
		}
	}
}

// Row 9: taken with its attempt or not at all, and finished later.
func TestACutWhileTakingLeavesAllOrNothing(t *testing.T) {
	t.Parallel()
	cutEverywhere(t, func(t *testing.T, n int, forward bool) bool {
		f, q := queued(t, 1)
		c, faulty, gone := cutting(t, f.pool)
		c.arm(n, forward)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		got, err := faulty.Take(ctx, "sms", 10)
		gone()

		taken := queryInt(t, f.pool, "SELECT count(*) FROM messages WHERE state = 'sending' AND attempt = 1")
		attempts := queryInt(t, f.pool, "SELECT count(*) FROM attempts")
		if taken != attempts {
			t.Errorf("%d messages taken, %d attempts", taken, attempts)
		}
		if err == nil && (len(got) != 1 || taken != 1) {
			t.Errorf("no error, %d returned, %d stored", len(got), taken)
		}
		if err != nil && len(got) != 0 {
			t.Errorf("error %v with %d messages", err, len(got))
		}
		exec(t, f.pool, "UPDATE messages SET next_at = now() WHERE state = 'sending'") // the lease ends
		if !finish(t, q, takeOne(t, q), db.Result{State: "sent", Outcome: "accepted"}) {
			t.Error("the message could not be finished later")
		}
		return c.wasHit()
	})
}

// Row 9: a result is written to the message and its attempt, or to neither.
func TestACutWhileWritingAResultLeavesAllOrNothing(t *testing.T) {
	t.Parallel()
	cutEverywhere(t, func(t *testing.T, n int, forward bool) bool {
		f, q := queued(t, 1)
		m := takeOne(t, q)
		c, faulty, gone := cutting(t, f.pool)
		c.arm(n, forward)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		r := db.Result{State: "sent", Outcome: "accepted", SentAgo: time.Second}
		written, err := faulty.Finish(ctx, m, r)
		gone()

		message := holds(t, f.pool, "state = 'sent'", m.ID)
		attempt := queryInt(t, f.pool, "SELECT count(*) FROM attempts WHERE outcome = 'accepted' AND ended_at IS NOT NULL") == 1
		if message != attempt {
			t.Errorf("message written: %t, attempt written: %t", message, attempt)
		}
		if written && !message || err == nil && (!written || !message) {
			t.Errorf("answered %t, %v; stored: %t", written, err, message)
		}
		if !message && !finish(t, q, m, r) {
			t.Error("the holder could not write it again")
		}
		return c.wasHit()
	})
}
