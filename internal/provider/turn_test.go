package provider_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"campaign-composer/internal/provider"
)

// Rows 8, 9. A request that waited for the channel is judged by the time it got
// its turn, not by the time it arrived: otherwise the recorded times would not be
// in the order of judging.
func TestARequestIsJudgedByTheTimeOfItsTurn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	holder, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback(ctx)
	if _, err := holder.Exec(ctx, "SELECT FROM channels WHERE name = 'sms' FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	done := make(chan answer, 1)
	go func() {
		a, _ := exchange("POST", base+"/messages", text(sms("waits")))
		done <- a
	}()
	time.Sleep(500 * time.Millisecond)
	var released time.Time
	if err := pool.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&released); err != nil {
		t.Fatal(err)
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if a := <-done; a.status != 200 {
		t.Fatalf("got %+v", a)
	}
	var at time.Time
	if err := pool.QueryRow(ctx, "SELECT at FROM requests WHERE key = 'waits'").Scan(&at); err != nil {
		t.Fatal(err)
	}
	if at.Before(released) {
		t.Errorf("judged at %v, before its turn at %v", at, released)
	}
}

// Row 11. The channel is free at a time between two whole seconds: a date cut to
// the second before would send the client back too early.
func TestTheDateOfRetryAfterIsRoundedUp(t *testing.T) {
	ctx := context.Background()
	pool := database(t)
	base := serving(t, pool, provider.Options{})
	if a := send(t, base, sms("warm")); a.status != 200 {
		t.Fatal(a)
	}

	// 100 requests passed at 0.3 s after a whole second, asked about at 0.6 s.
	second := time.Now().Truncate(time.Second).Add(time.Second)
	passed := second.Add(300 * time.Millisecond)
	time.Sleep(time.Until(second.Add(600 * time.Millisecond)))
	_, err := pool.Exec(ctx, `INSERT INTO requests (at, channel, passed, outcome)
		SELECT $1, 'sms', true, 'accepted' FROM generate_series(1, 100)`, passed)
	if err != nil {
		t.Fatal(err)
	}
	send(t, base, sms("first"))
	a := send(t, base, sms("second"))
	free := passed.Add(time.Second)
	until, err := http.ParseTime(a.retryAfter)
	if a.status != 429 || err != nil || until.Before(free) {
		t.Errorf("%d, Retry-After %q, want a date not before %v", a.status, a.retryAfter, free)
	}
}
