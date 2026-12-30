package main

import (
	"context"
	"testing"
	"time"
)

// A database that cannot be reached at the start ends no process, and a stop
// signal meanwhile ends it as usual.
func TestTheWorkerStopsAsUsualWhileTheDatabaseCannotBeReached(t *testing.T) {
	t.Parallel()
	env := map[string]string{
		"DATABASE_URL": "postgres://campaign_worker:x@127.0.0.1:1/x",
		"PROVIDER_URL": "http://127.0.0.1:1",
	}
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() { ended <- run(ctx, func(name string) string { return env[name] }) }()
	select {
	case err := <-ended:
		t.Fatalf("the worker ended by itself: %v", err)
	case <-time.After(3 * time.Second):
	}
	cancel()
	select {
	case err := <-ended:
		if err != nil {
			t.Errorf("run ended with %v when stopped", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the worker did not stop")
	}
}
