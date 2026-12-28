package provider_test

import (
	"context"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/provider"
)

// held locks the table of the messages against writing, as a slow database holds
// a write back. It can still be read.
func held(t *testing.T, pool *pgxpool.Pool) (release func()) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, "LOCK TABLE messages IN EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

// Rows 8, 14. A message is delivered when it is stored, so the limit has to hold
// for that moment too: writes that were held back must not arrive on top of the
// ones judged after them.
func TestMessagesHeldBackByTheDatabaseDoNotComeOnTopOfTheLimit(t *testing.T) {
	ctx := context.Background()
	pool := database(t)
	// Connections enough for many requests to be at work at once.
	own := reopened(t, pool, func(c *pgxpool.Config) { c.MaxConns = 40 })
	server := httptest.NewServer(provider.New(own, provider.Options{}))
	t.Cleanup(server.Close)
	base := server.URL

	// When the messages of sms became visible.
	type sample struct {
		at time.Time
		n  int
	}
	var samples []sample
	stop, polled := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(polled)
		for {
			var s sample
			err := pool.QueryRow(ctx, "SELECT clock_timestamp(), count(*) FROM messages WHERE channel = 'sms'").
				Scan(&s.at, &s.n)
			if err != nil {
				t.Errorf("poll: %v", err)
				return
			}
			samples = append(samples, s)
			select {
			case <-stop:
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}()

	release := held(t, pool)
	var wg sync.WaitGroup
	var first, second, emails map[int]int
	wg.Go(func() { first = burst(t, []string{base}, of("sms", "first", 100)) })
	time.Sleep(1300 * time.Millisecond)
	wg.Go(func() { second = burst(t, []string{base}, of("sms", "second", 100)) })
	wg.Go(func() { emails = burst(t, []string{base}, of("email", "other", 50)) })
	time.Sleep(700 * time.Millisecond)
	release()
	wg.Wait()
	time.Sleep(200 * time.Millisecond)
	close(stop)
	<-polled

	most := 0
	for i, from := range samples {
		for _, to := range samples[i:] {
			if to.at.Sub(from.at) <= 990*time.Millisecond {
				most = max(most, to.n-from.n)
			}
		}
	}
	if most > 100 {
		t.Errorf("%d messages became visible within one second", most)
	}
	for _, channel := range []string{"sms", "email"} {
		var stored int
		err := pool.QueryRow(ctx, `SELECT coalesce(max(n), 0) FROM (
			SELECT count(*) OVER (ORDER BY at RANGE BETWEEN '999999 microseconds' PRECEDING AND CURRENT ROW) AS n
			FROM messages WHERE channel = $1) x`, channel).Scan(&stored)
		if err != nil || stored > 100 {
			t.Errorf("%s: %d messages carry times within one second %v", channel, stored, err)
		}
	}
	var apart int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM messages m JOIN requests r
		ON r.key = m.key AND r.passed WHERE r.at <> m.at`).Scan(&apart)
	if err != nil || apart != 0 {
		t.Errorf("%d messages carry another time than they were judged by %v", apart, err)
	}

	// The other channel waits for the table, and is not limited by it.
	if emails[200] != 50 {
		t.Errorf("email meanwhile: %v, want 50 accepted", emails)
	}
	accepted := first[200] + second[200]
	if accepted < 100 || accepted+first[429]+second[429] != 200 {
		t.Errorf("sms: %v and %v, want 100 or more accepted and the rest refused", first, second)
	}
	time.Sleep(time.Second)
	if a := send(t, base, sms("afterwards")); a.status != 200 {
		t.Errorf("after the lock: %+v", a)
	}
}

// Rows 5, 14. A write held back for longer than a request may take.
func TestAWriteHeldTooLongIsAnswered503AndStoresNothing(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	release := held(t, pool)
	start := time.Now()
	a := send(t, base, sms("k"))
	if took := time.Since(start); a.status != 503 || took > 5500*time.Millisecond {
		t.Errorf("%d after %v, want 503 within 5 s", a.status, took)
	}
	release()
	time.Sleep(500 * time.Millisecond)
	if got := records(t, pool); len(got) != 0 {
		t.Errorf("stored afterwards: %q", got)
	}
	if a := send(t, base, sms("k")); a.status != 200 {
		t.Errorf("the next try: %+v", a)
	}
}
