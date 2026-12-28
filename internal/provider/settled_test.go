package provider_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"campaign-composer/internal/provider"
)

// What holds the times at which messages were settled. These are tests of the
// limit and do not run beside each other.

// Row 8. The clock since the boot says nothing across boots or machines.
func TestMessagesOfAnotherBootDoNotShutTheChannelByTheirSettling(t *testing.T) {
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	run(t, pool, `INSERT INTO requests (at, channel, passed, boot, outcome)
		SELECT clock_timestamp() - interval '10 seconds', 'sms', true, 'another boot', 'accepted'
		FROM generate_series(1, 100)`)
	if a := send(t, base, sms("k")); a.status != http.StatusOK {
		t.Errorf("after 100 of another boot, 10 s old: %+v, want 200", a)
	}
}

// Row 8. A provider that ended before it could say that its messages were
// committed: the next one says it.
func TestMessagesNeverSettledCountAsJustNowUntilTheNextProviderSettlesThem(t *testing.T) {
	pool := database(t)
	if got := burst(t, []string{serving(t, pool, provider.Options{})}, of("sms", "a", 100)); got[200] != 100 {
		t.Fatalf("100 before: %v", got)
	}
	time.Sleep(1100 * time.Millisecond)
	run(t, pool, "UPDATE requests SET settled = NULL")

	next := serving(t, pool, provider.Options{})
	if a := send(t, next, sms("refused")); a.status != http.StatusTooManyRequests {
		t.Errorf("100 that were never settled: %+v, want 429", a)
	}
	time.Sleep(1100 * time.Millisecond)
	if a := send(t, next, sms("later")); a.status != http.StatusOK {
		t.Errorf("1.1 s later: %+v, want 200", a)
	}
}

// Row 8. A provider stamps only what was committed before its own last judging;
// a message another one passed since must not get that earlier time.
func TestAProviderDoesNotSettleWhatAnotherPassedAfterItsLastJudging(t *testing.T) {
	pool := database(t)
	ownClock(t, pool)
	a := serving(t, pool, provider.Options{})
	b := serving(t, pool, provider.Options{})

	if got := send(t, a, sms("by a")); got.status != 200 {
		t.Fatal(got)
	}
	time.Sleep(1100 * time.Millisecond)
	start := time.Now()
	if got := send(t, b, sms("by b")); got.status != 200 {
		t.Fatal(got)
	}
	if got := burst(t, []string{a}, of("sms", "more", 99)); got[200] != 99 {
		t.Fatalf("99 after it: %v", got)
	}
	run(t, pool, "UPDATE clock SET ahead = '2 seconds'")
	got := send(t, a, sms("too many"))
	if took := time.Since(start); got.status != http.StatusTooManyRequests {
		t.Errorf("the 101st within %v of the message of b: %+v, want 429", took, got)
	}
}

// Row 8. The cost of settling with the next judging: the newest message of
// another provider is not yet settled, so after an idle spell behind it a burst
// may pass one less than the limit. It must never pass one more.
func TestAfterAnIdleSpellBehindAnotherProviderABurstPasses99Or100(t *testing.T) {
	pool := database(t)
	a := serving(t, pool, provider.Options{})
	b := serving(t, pool, provider.Options{})

	if got := send(t, a, sms("by a")); got.status != 200 {
		t.Fatal(got)
	}
	time.Sleep(1100 * time.Millisecond)
	if got := burst(t, []string{b}, of("sms", "b", 150)); got[200] < 99 || got[200] > 100 {
		t.Errorf("150 after an idle spell: %v, want 99 or 100 accepted", got)
	}
}

// Row 17. The provider comes up on a database of the version before, with what
// it recorded.
func TestADatabaseWithRequestsRecordedBeforeSettlingIsBroughtUpToDate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := database(t)
	run(t, pool, "DROP INDEX requests_order")
	run(t, pool, "ALTER TABLE requests DROP COLUMN settled, DROP COLUMN boot")
	run(t, pool, "DELETE FROM schema_migrations WHERE name = 'migrations/003_settled.sql'")
	run(t, pool, `INSERT INTO requests (at, channel, passed, outcome)
		SELECT clock_timestamp() - interval '10 seconds', 'sms', true, 'accepted' FROM generate_series(1, 100)`)

	if err := provider.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if a := send(t, serving(t, pool, provider.Options{}), sms("k")); a.status != http.StatusOK {
		t.Errorf("%+v, want 200", a)
	}
}
