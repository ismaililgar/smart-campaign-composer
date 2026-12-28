package main

import (
	"context"
	"net"
	"testing"
	"time"
)

// Row 8. A provider that starts again does not know what the one before it
// passed in its last second, so it lets that second go by before it listens.

// prepared returns a deployment whose database is made, so that a start of it
// takes little time of its own.
func prepared(t *testing.T) deployment {
	t.Helper()
	d := deploy(t)
	_, stop := d.start(t)
	stop()
	return d
}

func TestTheProviderListensASecondAfterItsStart(t *testing.T) {
	t.Parallel()
	d := prepared(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var waited time.Duration
	start := time.Now()
	err := run(ctx, d.getenv, func() (net.Listener, error) {
		waited = time.Since(start)
		cancel() // nothing more to see
		return net.Listen("tcp", "127.0.0.1:0")
	})
	if err != nil {
		t.Fatal(err)
	}
	if waited < time.Second || waited > 5*time.Second {
		t.Errorf("listening began %v after the start, want 1 s or a little more", waited)
	}
}

func TestAStopBeforeTheProviderListensEndsItWithoutError(t *testing.T) {
	t.Parallel()
	d := prepared(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	start := time.Now()
	time.AfterFunc(600*time.Millisecond, cancel)
	listened := false
	err := run(ctx, d.getenv, func() (net.Listener, error) {
		listened = true
		cancel()
		return net.Listen("tcp", "127.0.0.1:0")
	})
	if took := time.Since(start); err != nil || listened || took > 950*time.Millisecond {
		t.Errorf("stopped after 600 ms: error %v, listened %v, ended after %v", err, listened, took)
	}
}
