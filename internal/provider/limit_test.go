package provider_test

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/provider"
)

// The tests of the limit do not run beside each other: a burst has to fit into
// one second.

// of returns n messages of a channel with keys of their own.
func of(channel, prefix string, n int) []provider.Message {
	all := make([]provider.Message, n)
	for i := range all {
		all[i] = sms(prefix + " " + count(i))
		if channel == "email" {
			all[i] = email(prefix + " " + count(i))
		}
	}
	return all
}

// burst sends each message once, at the same time, and counts the statuses.
func burst(t *testing.T, bases []string, messages []provider.Message) map[int]int {
	t.Helper()
	statuses := map[int]int{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, m := range messages {
		wg.Go(func() {
			<-start
			a, err := exchange("POST", bases[i%len(bases)]+"/messages", text(m))
			if err != nil {
				t.Errorf("send %s: %v", m.Key, err)
			}
			mu.Lock()
			defer mu.Unlock()
			statuses[a.status]++
		})
	}
	close(start)
	wg.Wait()
	return statuses
}

// busiest returns the most requests of a channel that passed the limit in any
// second, by the times the provider judged them by.
func busiest(t *testing.T, pool *pgxpool.Pool, channel string) (most int) {
	t.Helper()
	err := pool.QueryRow(context.Background(), `SELECT coalesce(max(n), 0) FROM (
		SELECT count(*) OVER (ORDER BY at RANGE BETWEEN '999999 microseconds' PRECEDING AND CURRENT ROW) AS n
		FROM requests WHERE passed AND channel = $1) x`, channel).Scan(&most)
	if err != nil {
		t.Fatalf("busiest second: %v", err)
	}
	return most
}

// Row 8.
func TestEachChannelPasses100MessagesInASecond(t *testing.T) {
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	start := time.Now()
	got := burst(t, []string{base}, append(of("sms", "a", 101), of("email", "b", 101)...))
	if took := time.Since(start); took > time.Second {
		t.Logf("the burst took %v", took)
	}
	if got[200] != 200 || got[429] != 2 {
		t.Errorf("101 on each channel: %v, want 200 accepted and 2 refused", got)
	}
	for _, channel := range []string{"sms", "email"} {
		if n := busiest(t, pool, channel); n != 100 {
			t.Errorf("%s: %d in the busiest second, want 100", channel, n)
		}
	}
	time.Sleep(time.Second)
	if a := send(t, base, sms("afterwards")); a.status != 200 {
		t.Errorf("a second later: %+v", a)
	}
}

// Row 8. A limit for each second of the clock would open again at its edge.
func TestTheLimitDoesNotStartAgainAtTheEdgeOfASecond(t *testing.T) {
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(1600 * time.Millisecond)))
	if got := burst(t, []string{base}, of("sms", "before", 100)); got[200] != 100 {
		t.Fatalf("100 before the edge: %v", got)
	}
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second + 10*time.Millisecond)))
	if got := burst(t, []string{base}, of("sms", "after", 20)); got[429] != 20 {
		t.Errorf("20 after the edge: %v, want all refused", got)
	}
}

// Row 8.
func TestOfferedMoreThanTheLimitAChannelGoesOnAt100ASecond(t *testing.T) {
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	var wg sync.WaitGroup
	var mu sync.Mutex
	statuses := map[int]int{}
	tick := time.NewTicker(time.Second / 130)
	defer tick.Stop()
	for _, m := range of("sms", "steady", 390) {
		<-tick.C
		wg.Go(func() {
			a, err := exchange("POST", base+"/messages", text(m))
			if err != nil {
				t.Error(err)
			}
			mu.Lock()
			defer mu.Unlock()
			statuses[a.status]++
		})
	}
	wg.Wait()
	if statuses[200]+statuses[429] != 390 || statuses[429] == 0 || statuses[200] < 250 {
		t.Errorf("130 a second for 3 s: %v, want at least 250 accepted and the rest refused", statuses)
	}
	if n := busiest(t, pool, "sms"); n > 100 {
		t.Errorf("%d in one second", n)
	}
}

// Row 8.
func TestRepeatsCountForTheLimit(t *testing.T) {
	base := serving(t, database(t), provider.Options{})

	if got := burst(t, []string{base}, slices.Repeat([]provider.Message{sms("one")}, 100)); got[200] != 100 {
		t.Fatalf("100 repeats: %v", got)
	}
	if a := send(t, base, sms("another")); a.status != 429 {
		t.Errorf("after 100 repeats of one key: %+v, want 429", a)
	}
}

// entry is one recorded request; "" stands for what is not known.
type entry struct {
	channel, key, outcome string
	passed                bool
}

func entries(t *testing.T, pool *pgxpool.Pool, since time.Time) map[entry]int {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT coalesce(channel, ''), coalesce(key, ''), outcome, passed, at
		FROM requests`)
	if err != nil {
		t.Fatalf("requests: %v", err)
	}
	all := map[entry]int{}
	var e entry
	var at time.Time
	if _, err := pgx.ForEachRow(rows, []any{&e.channel, &e.key, &e.outcome, &e.passed, &at}, func() error {
		all[e]++
		if at.Before(since.Add(-time.Second)) || at.After(time.Now().Add(time.Second)) {
			t.Errorf("%+v recorded at %v", e, at)
		}
		return nil
	}); err != nil {
		t.Fatalf("requests: %v", err)
	}
	return all
}

// Row 9. The outcomes of the chosen errors are with their tests.
func TestEveryRequestIsRecordedOnce(t *testing.T) {
	pool := database(t)
	base := serving(t, pool, provider.Options{})
	start := time.Now()

	send(t, base, sms("k"))
	send(t, base, sms("k"))
	other := sms("k")
	other.Body = "other"
	send(t, base, other)
	for _, body := range []string{
		"not JSON",
		`{"key":"bad","channel":"sms","address":"a","body":""}`,
		`{"key":"bad","channel":"push","address":"a","body":"b"}`,
		`{"key":"` + count(1) + `\u0000","channel":"email","address":"a","body":"b"}`,
	} {
		if a, err := exchange("POST", base+"/messages", body); err != nil || a.status != 400 {
			t.Fatalf("%s: %+v %v", body, a, err)
		}
	}
	state(t, base, "k")
	state(t, base, "unknown")
	burst(t, []string{base}, slices.Repeat([]provider.Message{email("e")}, 200))

	want := map[entry]int{
		{"sms", "k", "accepted", true}:      2,
		{"sms", "k", "conflict", true}:      1,
		{"", "", "invalid", false}:          1,
		{"sms", "bad", "invalid", false}:    1,
		{"", "bad", "invalid", false}:       1,
		{"email", "", "invalid", false}:     1,
		{"sms", "k", "found", false}:        1,
		{"", "unknown", "not_found", false}: 1,
		{"email", "e", "accepted", true}:    100,
		{"email", "e", "over_limit", false}: 100,
	}
	got := entries(t, pool, start)
	for e, n := range want {
		if got[e] != n {
			t.Errorf("%+v recorded %d times, want %d", e, got[e], n)
		}
		delete(got, e)
	}
	if len(got) != 0 {
		t.Errorf("also recorded: %v", got)
	}
}

// Row 10.
func TestTwoProvidersAndARestartShareOneLimit(t *testing.T) {
	pool := database(t)
	bases := []string{serving(t, pool, provider.Options{}), serving(t, pool, provider.Options{})}

	if got := burst(t, bases, of("sms", "two", 160)); got[200] != 100 || got[429] != 60 {
		t.Errorf("two providers: %v, want 100 accepted in all", got)
	}
	restarted := serving(t, pool, provider.Options{})
	if a := send(t, restarted, sms("after the restart")); a.status != 429 {
		t.Errorf("a provider started in a full second: %+v, want 429", a)
	}
	if n := busiest(t, pool, "sms"); n != 100 {
		t.Errorf("%d in the busiest second", n)
	}
}

// Rows 5, 10. A provider whose database goes silent must not keep the channel:
// the others use it while the silent connection is still open.
func TestASilentDatabaseDoesNotKeepTheChannelShut(t *testing.T) {
	for _, forward := range []bool{false, true} {
		for n := 1; ; n++ {
			if n > 12 {
				t.Fatal("more writes than expected")
			}
			pool := database(t)
			p, base := behind(t, pool)
			direct := serving(t, pool, provider.Options{})
			if a := send(t, base, sms("warm")); a.status != 200 {
				t.Fatalf("before the fault: %+v", a)
			}
			p.arm(n, true, forward)
			send(t, base, sms("k"))
			start := time.Now()
			a := send(t, direct, sms("next"))
			if a.status != 200 || time.Since(start) > 2*time.Second {
				t.Errorf("write %d silent (forwarded %v): the next request got %d after %v",
					n, forward, a.status, time.Since(start).Round(time.Millisecond))
			}
			if !p.close() {
				break
			}
		}
	}
}

// Row 11.
func TestRetryAfterAlternatesAndIsNotTooShort(t *testing.T) {
	pool := database(t)
	base := serving(t, pool, provider.Options{})
	burst(t, []string{base}, append(of("sms", "a", 100), of("email", "b", 100)...))

	var free time.Time // when the sms channel lets a message pass again
	err := pool.QueryRow(context.Background(), `SELECT min(at) + interval '1 second' FROM requests
		WHERE passed AND channel = 'sms'`).Scan(&free)
	if err != nil {
		t.Fatalf("when the channel is free: %v", err)
	}
	seconds := func(a answer) {
		t.Helper()
		n, err := strconv.Atoi(a.retryAfter)
		if a.status != 429 || err != nil || n < 1 || n > 2 || time.Now().Add(time.Duration(n)*time.Second).Before(free) {
			t.Errorf("%d, Retry-After %q, want seconds that reach %v", a.status, a.retryAfter, free)
		}
	}
	date := func(a answer) {
		t.Helper()
		until, err := http.ParseTime(a.retryAfter)
		if a.status != 429 || err != nil || until.Before(free) || until.After(free.Add(3*time.Second)) {
			t.Errorf("%d, Retry-After %q, want an HTTP date from %v on", a.status, a.retryAfter, free)
		}
	}
	seconds(send(t, base, sms("refused 1")))
	date(send(t, base, sms("refused 2")))
	seconds(send(t, base, email("refused 3")))
	seconds(send(t, base, sms("refused 4")))
	date(send(t, base, sms("refused 5")))
	date(send(t, base, email("refused 6")))
	if a := state(t, base, "refused 1"); a.status != 404 {
		t.Errorf("a refused key: %+v, want no record", a)
	}

	a := send(t, base, sms("waits"))
	seconds(a)
	wait, _ := strconv.Atoi(a.retryAfter)
	time.Sleep(time.Duration(wait) * time.Second)
	if a := send(t, base, sms("waits")); a.status != 200 {
		t.Errorf("after the wait it was told: %+v", a)
	}
}
