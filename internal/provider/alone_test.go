package provider_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/provider"
)

// The second a provider counts by its own clock holds by itself, when the times
// of the machine in the database say nothing: its records carry another boot
// here. These are tests of the limit and do not run beside each other.

func ofAnotherBoot(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	run(t, pool, `CREATE FUNCTION elsewhere() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN NEW.boot := 'another boot'; RETURN NEW; END $$`)
	run(t, pool, `CREATE TRIGGER elsewhere BEFORE INSERT ON requests FOR EACH ROW EXECUTE FUNCTION elsewhere()`)
}

// Row 8.
func TestTheProvidersOwnSecondHoldsAClockSetForward(t *testing.T) {
	pool := database(t)
	ofAnotherBoot(t, pool)
	base := clocked(t, pool, running)

	start := time.Now() // before any of the 100 is committed
	if got := burst(t, []string{base}, of("sms", "a", 100)); got[200] != 100 {
		t.Fatalf("100 before: %v", got)
	}
	run(t, pool, "UPDATE clock SET ahead = '2 seconds'")
	time.Sleep(time.Until(start.Add(960 * time.Millisecond)))
	a := send(t, base, sms("early"))
	if took := time.Since(start); took >= time.Second {
		t.Fatalf("asked too late to tell: %v", took)
	}
	if a.status != http.StatusTooManyRequests {
		t.Errorf("less than 1 s after the first of 100: %+v, want 429", a)
	}
}

// Rows 8, 14.
func TestTheProvidersOwnSecondStartsAtTheCommit(t *testing.T) {
	pool := database(t)
	ofAnotherBoot(t, pool)
	slowCommits(t, pool)
	server := httptest.NewServer(provider.New(reopened(t, pool, func(c *pgxpool.Config) { c.MaxConns = 40 }), provider.Options{}))
	t.Cleanup(server.Close)

	if a := send(t, server.URL, sms("slow")); a.status != http.StatusOK {
		t.Fatal(a)
	}
	// The slow one has just been delivered: 99 more have room.
	if got := burst(t, []string{server.URL}, of("sms", "b", 120)); got[200] != 99 {
		t.Errorf("120 right after a commit of 2 s: %v, want 99 accepted", got)
	}
}

// Row 8.
func TestTheProvidersOwnSecondCountsALostAnswer(t *testing.T) {
	pool := database(t)
	ofAnotherBoot(t, pool)
	ownClock(t, pool)
	p, base := loses(t, pool)
	start := time.Now()
	if got := burst(t, []string{base}, of("sms", "a", 99)); got[200] != 99 {
		t.Fatalf("99 before: %v", got)
	}
	if !loseAnswer(t, pool, p, base, 2, sms("lost")) {
		t.Fatal("the lost answer left no message")
	}
	run(t, pool, "UPDATE clock SET ahead = '2 seconds'")
	p.arm(0)
	a := send(t, base, sms("next"))
	if took := time.Since(start); a.status != http.StatusTooManyRequests {
		t.Errorf("after 99 and one lost: %+v after %v, want 429", a, took)
	}
}

// Row 8.
func TestTheProvidersOwnSecondCounts100LostAnswers(t *testing.T) {
	pool := database(t)
	ofAnotherBoot(t, pool)
	ownClock(t, pool)
	p, base := loses(t, pool)
	for i := range 100 {
		p.arm(0)
		state(t, base, "none") // opens the connection again
		if !loseAnswer(t, pool, p, base, 2, sms("lost "+count(i))) {
			t.Fatalf("message %d was not stored", i)
		}
	}
	run(t, pool, "UPDATE clock SET ahead = '2 seconds'")
	p.arm(0)
	state(t, base, "none")
	if a := send(t, base, sms("next")); a.status != http.StatusTooManyRequests {
		t.Errorf("after 100 lost answers: %+v, want 429", a)
	}
}
