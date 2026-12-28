package provider_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/provider"
)

// The state of a key is not told while a request for it waits inside the
// provider, where the database knows nothing of it yet.

// channelHeld locks the row of a channel, so that a judging of it waits and the
// requests after it queue inside the provider.
func channelHeld(t *testing.T, pool *pgxpool.Pool, channel string) (release func()) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, "SELECT FROM channels WHERE name = $1 FOR UPDATE", channel); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

// later sends m in the background.
func later(base, key string) <-chan answer {
	done := make(chan answer, 1)
	go func() {
		a, _ := exchange("POST", base+"/messages", text(sms(key)))
		done <- a
	}()
	return done
}

// asked asks for the state of key in the background.
func asked(base, key string) <-chan answer {
	done := make(chan answer, 1)
	go func() {
		a, _ := exchange("GET", base+"/messages/"+key, "")
		done <- a
	}()
	return done
}

func TestTheStateOfAQueuedRequestIsToldWhenItIsDecided(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	release := channelHeld(t, pool, "sms")
	first := later(base, "first")
	time.Sleep(300 * time.Millisecond)
	// The sender of the second one leaves; its request stays.
	ctx, leave := context.WithCancel(context.Background())
	defer leave()
	request, err := http.NewRequestWithContext(ctx, "POST", base+"/messages", strings.NewReader(text(sms("second"))))
	if err != nil {
		t.Fatal(err)
	}
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		if response, err := client.Do(request); err == nil {
			response.Body.Close()
		}
	}()
	time.Sleep(300 * time.Millisecond)
	leave()
	<-gone
	state := asked(base, "second")
	time.Sleep(500 * time.Millisecond)
	release()
	if a := <-first; a.status != 200 {
		t.Errorf("the first request: %+v", a)
	}
	if a := <-state; a.status != 200 || a.State != "accepted" {
		t.Errorf("the state of the queued one: %+v, want 200 accepted", a)
	}
}

func TestStateQueriesOfAnUndecidedKeyHoldNoConnection(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{}) // 4 connections

	release := channelHeld(t, pool, "sms")
	sent := later(base, "k")
	time.Sleep(300 * time.Millisecond)
	var states []<-chan answer
	for range 20 {
		states = append(states, asked(base, "k"))
	}
	time.Sleep(300 * time.Millisecond)
	start := time.Now()
	a, err := exchange("POST", base+"/messages", text(email("other")))
	if took := time.Since(start); err != nil || a.status != 200 || took > time.Second {
		t.Errorf("a message of the other channel: %+v %v after %v, want 200 within 1 s", a, err, took)
	}
	release()
	if a := <-sent; a.status != 200 {
		t.Errorf("the request: %+v", a)
	}
	for i, state := range states {
		if a := <-state; a.status != 200 || a.State != "accepted" {
			t.Errorf("state query %d: %+v, want 200 accepted", i, a)
		}
	}
}

// A sender sends again while its first request still waits, so that the key is
// undecided for longer than a state query may take.
func TestTheStateOfAKeyQueuedTooLongIsNotTold(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	release := channelHeld(t, pool, "sms")
	first := later(base, "first")
	time.Sleep(300 * time.Millisecond)
	k := later(base, "k")
	time.Sleep(300 * time.Millisecond)
	start := time.Now()
	state := asked(base, "k")
	time.Sleep(3 * time.Second)
	again := later(base, "k")
	a := <-state
	if took := time.Since(start); a.status != http.StatusServiceUnavailable || took > 5500*time.Millisecond {
		t.Errorf("%+v after %v, want 503 within 5 s", a, took)
	}
	time.Sleep(time.Until(start.Add(5700 * time.Millisecond)))
	release()
	<-first
	<-k
	if a := <-again; a.status != 200 {
		t.Errorf("the request sent again: %+v", a)
	}
}

// Whatever ends a request, its key is not left undecided.
func TestARequestThatFailedLeavesItsKeyToBeAsked(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{Choose: func(m provider.Message) provider.Outcome {
		if m.Key == "panics" {
			panic(http.ErrAbortHandler)
		}
		return provider.Normal
	}})

	if _, err := exchange("POST", base+"/messages", text(sms("panics"))); err == nil {
		t.Fatal("want no answer")
	}
	run(t, pool, "ALTER TABLE messages ADD CONSTRAINT no_fails CHECK (key <> 'fails')")
	if a := send(t, base, sms("fails")); a.status != 503 {
		t.Fatalf("%+v, want 503", a)
	}
	for _, key := range []string{"panics", "fails"} {
		start := time.Now()
		a := state(t, base, key)
		if took := time.Since(start); a.status != http.StatusNotFound || took > time.Second {
			t.Errorf("%s: %+v after %v, want 404 at once", key, a, took)
		}
	}
}
