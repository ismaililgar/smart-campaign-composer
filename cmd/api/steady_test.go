package main

import (
	"context"
	"net"
	"testing"
	"time"

	"campaign-composer/internal/db/dbtest"
)

// The name starts with TestLogin because the process logs in as the app.
func TestLoginOfTheProcessThatMovesTheSteadyClock(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, getenv := environment(t)
	_, stop := running(t, func(ctx context.Context, listen func() (net.Listener, error)) error {
		return run(ctx, getenv, listen)
	})
	read := func() (at string) {
		t.Helper()
		err := observer.QueryRow(context.Background(), "SELECT coalesce(at::text, '') FROM steady_clock").Scan(&at)
		if err != nil {
			t.Fatal(err)
		}
		return at
	}

	moves, last := -1, ""
	for deadline := time.Now().Add(5 * time.Second); moves < 3; time.Sleep(50 * time.Millisecond) {
		if at := read(); at != "" && at != last {
			moves, last = moves+1, at
		}
		if time.Now().After(deadline) {
			t.Fatal("the steady clock is not moved again and again")
		}
	}

	if err := stop(); err != nil {
		t.Errorf("run ended with %v when stopped", err)
	}
	left := read()
	time.Sleep(time.Second)
	if now := read(); now != left {
		t.Errorf("the steady clock went from %s to %s with no process", left, now)
	}
}
