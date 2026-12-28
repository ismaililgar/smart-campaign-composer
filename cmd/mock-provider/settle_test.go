package main

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Row 8. A provider that ended may have left a commit at work in the database.
// It holds the row of its channel until then, and the second that a new
// provider lets go by counts from its end.

// atWork holds the row of a channel in the database of the provider, as a
// commit that is still at work does.
func atWork(t *testing.T, d deployment) (end func()) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, d.env["PROVIDER_DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(ctx) })
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT FROM channels WHERE name = 'sms' FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

// starting runs a provider and says when it began to listen, which ends it, and
// with what run ended.
func starting(ctx context.Context, d deployment) (listened <-chan time.Time, ended <-chan error) {
	ctx, cancel := context.WithCancel(ctx)
	at, done := make(chan time.Time, 1), make(chan error, 1)
	go func() {
		defer cancel()
		done <- run(ctx, d.getenv, func() (net.Listener, error) {
			at <- time.Now()
			cancel()
			return net.Listen("tcp", "127.0.0.1:0")
		})
	}()
	return at, done
}

func TestTheProviderListensASecondAfterACommitLeftAtWork(t *testing.T) {
	t.Parallel()
	d := prepared(t)
	end := atWork(t, d)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	listened, ended := starting(ctx, d)
	time.Sleep(1500 * time.Millisecond)
	released := time.Now()
	end()
	if err := <-ended; err != nil {
		t.Fatal(err)
	}
	select {
	case at := <-listened:
		if after := at.Sub(released); after < time.Second || after > 5*time.Second {
			t.Errorf("listening began %v after the commit ended, want 1 s or a little more", after)
		}
	default:
		t.Error("it never listened")
	}
}

func TestAStopWhileACommitIsAtWorkEndsTheProviderWithoutError(t *testing.T) {
	t.Parallel()
	d := prepared(t)
	atWork(t, d)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	listened, ended := starting(ctx, d)

	// Stopped once it is seen to wait for the row.
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var waiting bool
		err := d.campaigns.QueryRow(context.Background(), `SELECT EXISTS (SELECT FROM pg_stat_activity
			WHERE datname = $1 AND wait_event_type = 'Lock' AND query LIKE '%channels%')`, d.name).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if len(listened) > 0 || time.Now().After(deadline) {
			t.Fatal("it does not wait for the commit at work")
		}
	}
	stop()
	select {
	case err := <-ended:
		if err != nil || len(listened) > 0 {
			t.Errorf("error %v, listened %v", err, len(listened) > 0)
		}
	case <-time.After(5 * time.Second):
		t.Error("the provider did not stop")
	}
}

// The stop during the second after it, without depending on how long the
// preparation takes: the row is held until the provider is seen to wait for it.
func TestAStopDuringTheQuietSecondEndsTheProviderWithoutError(t *testing.T) {
	t.Parallel()
	d := prepared(t)
	end := atWork(t, d)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	listened, ended := starting(ctx, d)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var waiting bool
		err := d.campaigns.QueryRow(context.Background(), `SELECT EXISTS (SELECT FROM pg_stat_activity
			WHERE datname = $1 AND wait_event_type = 'Lock' AND query LIKE '%channels%')`, d.name).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if len(listened) > 0 || time.Now().After(deadline) {
			t.Fatal("it does not wait for the commit at work")
		}
	}
	end()
	time.Sleep(200 * time.Millisecond) // within the quiet second
	stop()
	select {
	case err := <-ended:
		if err != nil || len(listened) > 0 {
			t.Errorf("error %v, listened %v", err, len(listened) > 0)
		}
	case <-time.After(5 * time.Second):
		t.Error("the provider did not stop")
	}
}
