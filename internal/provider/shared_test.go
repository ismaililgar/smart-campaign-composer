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

// Row 8. Providers on one machine share the limit.
func TestTwoProvidersAndAClockSetForwardPassNoSecond100(t *testing.T) {
	pool := database(t)
	ownClock(t, pool)
	bases := []string{serving(t, pool, provider.Options{}), serving(t, pool, provider.Options{})}
	if got := burst(t, bases, of("sms", "a", 200)); got[200] != 100 {
		t.Fatalf("200 to two providers: %v, want 100 accepted", got)
	}
	run(t, pool, "UPDATE clock SET ahead = '2 seconds'")
	if got := burst(t, bases, of("sms", "b", 200)); got[429] != 200 {
		t.Errorf("200 more after the clock was set 2 s forward: %v, want all refused", got)
	}
	time.Sleep(1100 * time.Millisecond)
	if got := burst(t, bases, of("sms", "c", 50)); got[200] != 50 {
		t.Errorf("1.1 s later: %v, want 50 accepted", got)
	}
}

func TestASlowCommitAtOneProviderDoesNotLetAnotherPassMore(t *testing.T) {
	pool := database(t)
	slowCommits(t, pool)
	big := func(c *pgxpool.Config) { c.MaxConns = 40 }
	a := httptest.NewServer(provider.New(reopened(t, pool, big), provider.Options{}))
	t.Cleanup(a.Close)
	b := httptest.NewServer(provider.New(reopened(t, pool, big), provider.Options{}))
	t.Cleanup(b.Close)

	most := visible(t, pool)
	var wg sync.WaitGroup
	wg.Go(func() {
		if got, err := exchange("POST", a.URL+"/messages", text(sms("slow"))); err != nil || got.status != 200 {
			t.Errorf("the slow one: %+v %v", got, err)
		}
	})
	time.Sleep(30 * time.Millisecond)
	accepted := 1
	for round := range 8 {
		accepted += burst(t, []string{b.URL}, of("sms", "burst "+count(round), 60))[200]
		time.Sleep(200 * time.Millisecond)
	}
	wg.Wait()
	if n := most(); n > 100 {
		t.Errorf("%d messages became visible within one second", n)
	}
	if accepted < 100 {
		t.Errorf("%d accepted in all, want at least 100", accepted)
	}
}

// A commit that was slow is settled by its end, not by its judging: also after
// its provider has judged again.
func TestASlowCommitIsCountedFromItsEndByAnotherProvider(t *testing.T) {
	pool := database(t)
	slowCommits(t, pool)
	a := serving(t, pool, provider.Options{})
	b := serving(t, pool, provider.Options{})

	most := visible(t, pool)
	for _, key := range []string{"slow", "next"} {
		if got := send(t, a, sms(key)); got.status != 200 {
			t.Fatalf("%s: %+v", key, got)
		}
	}
	if got := burst(t, []string{b}, of("sms", "b", 100)); got[200] > 98 {
		t.Errorf("right after 2 had been delivered: %v, want at most 98 accepted", got)
	}
	time.Sleep(50 * time.Millisecond) // for the last look
	if n := most(); n > 100 {
		t.Errorf("%d messages became visible within one second", n)
	}
}

// The write of a provider that has gone reaches the database after another one
// has passed its 100, and the clock of the database was set forward in between.
func TestTheLateWriteOfADeadProviderIsNotOneTooMany(t *testing.T) {
	pool := database(t)
	ownClock(t, pool)
	p, dead := keptBack(t, pool)
	if got := send(t, dead, sms("warm")); got.status != 200 {
		t.Fatal(got)
	}
	p.arm(2) // the write that judges
	gaveUp := later(dead, "late")
	time.Sleep(1200 * time.Millisecond)
	fresh := serving(t, pool, provider.Options{})
	if got := burst(t, []string{fresh}, of("sms", "b", 100)); got[200] < 99 {
		t.Fatalf("100 to the other provider: %v", got)
	}
	run(t, pool, "UPDATE clock SET ahead = '2 seconds'")
	if !p.late() {
		t.Fatal("no write was kept")
	}
	time.Sleep(300 * time.Millisecond)
	var judged int
	err := pool.QueryRow(context.Background(), "SELECT count(*) FROM requests WHERE key = 'late'").Scan(&judged)
	if err != nil || judged != 1 {
		t.Fatalf("the late write was not judged: %d %v", judged, err)
	}
	if stored := len(records(t, pool)) - 1; stored > 100 {
		t.Errorf("%d messages stored within one second", stored)
	}
	<-gaveUp
}
