package main

// api listens only once the steady clock has started: an attempt of the model
// begun before would end at once.

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
)

// The name starts with TestLogin because the process logs in as the app.
func TestLoginOfTheProcessThatListensOnlyOnceTheClockHasStarted(t *testing.T) {
	dbtest.LockAppRole(t)
	ctx := context.Background()
	for _, c := range []struct {
		name         string
		locked, stop bool // the row cannot be moved for 3 s; told to stop meanwhile
	}{
		{"an hour behind", false, false},
		{"the row locked", true, false},
		{"stopped while the row is locked", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			observer, getenv := environment(t)
			if err := db.Migrate(ctx, observer); err != nil {
				t.Fatal(err)
			}
			exec := func(sql string) {
				t.Helper()
				if _, err := observer.Exec(ctx, sql); err != nil {
					t.Fatal(err)
				}
			}
			exec("UPDATE steady_clock SET at = now() - interval '1 hour', seen_at = now() - interval '1 hour'")
			release := func() {}
			if c.locked {
				tx, err := observer.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				release = sync.OnceFunc(func() { tx.Rollback(ctx) })
				t.Cleanup(release)
				if _, err := tx.Exec(ctx, "SELECT FROM steady_clock FOR UPDATE"); err != nil {
					t.Fatal(err)
				}
			}
			env := func(name string) string {
				if name == "SEED_PEOPLE" {
					return "false"
				}
				return getenv(name)
			}
			// What the clock was like when the listener was opened.
			behind := make(chan bool, 1)
			start := func(ctx context.Context, listen func() (net.Listener, error)) error {
				return run(ctx, env, func() (net.Listener, error) {
					var is bool
					err := observer.QueryRow(context.Background(),
						"SELECT clock_timestamp() - at > interval '1 minute' FROM steady_clock").Scan(&is)
					if err != nil {
						t.Error(err)
					}
					behind <- is
					return listen()
				})
			}

			if c.stop {
				stopping, cancel := context.WithCancel(ctx)
				ended := make(chan error, 1)
				go func() {
					ended <- start(stopping, func() (net.Listener, error) { return net.Listen("tcp", "127.0.0.1:0") })
				}()
				time.Sleep(3 * time.Second)
				if len(behind) != 0 {
					t.Error("listening while the clock cannot start")
				}
				cancel()
				select {
				case err := <-ended:
					if err != nil {
						t.Errorf("run ended with %v when stopped", err)
					}
				case <-time.After(10 * time.Second):
					t.Error("the process did not stop")
				}
				return
			}
			if c.locked {
				timer := time.AfterFunc(3*time.Second, func() {
					if len(behind) != 0 {
						t.Error("listening while the clock cannot start")
					}
					release()
				})
				defer timer.Stop()
			}
			base, stop := running(t, start)
			if <-behind {
				t.Error("listening before the gap was added")
			}
			id := post(t, base, "İzmir'deki herkese SMS")
			var left float64
			err := observer.QueryRow(ctx,
				"SELECT extract(epoch FROM attempt_ends_at - steady_now())::float8 FROM campaigns WHERE id = $1", id).Scan(&left)
			if err != nil {
				t.Fatal(err)
			}
			if left < 65 || left > 70.5 {
				t.Errorf("an attempt started right after has %.1f s left, want its 70", left)
			}
			if err := stop(); err != nil {
				t.Errorf("run ended with %v when stopped", err)
			}
		})
	}
}
