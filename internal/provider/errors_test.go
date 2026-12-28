package provider_test

import (
	"context"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/provider"
)

// chosen is the outcome the test wants for the next requests.
type chosen struct {
	mu      sync.Mutex
	outcome provider.Outcome
}

func (c *chosen) next(outcome provider.Outcome) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.outcome = outcome
}

func (c *chosen) choose(provider.Message) provider.Outcome {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.outcome
}

// Row 12.
func TestATemporaryErrorAndARandom429StoreNothing(t *testing.T) {
	t.Parallel()
	pool := database(t)
	c := &chosen{}
	base := serving(t, pool, provider.Options{Choose: c.choose})

	for _, failure := range []struct {
		outcome provider.Outcome
		status  int
	}{{provider.Temporary, 503}, {provider.RateLimited, 429}} {
		key := string(failure.outcome)
		c.next(failure.outcome)
		a := send(t, base, sms(key))
		if a.status != failure.status || (a.retryAfter != "") != (failure.status == 429) {
			t.Errorf("%s: %+v", key, a)
		}
		// Row 6.
		if a := state(t, base, key); a.status != 404 {
			t.Errorf("state after %s: %+v, want 404", key, a)
		}
		c.next(provider.Normal)
		accepted := send(t, base, sms(key))
		if accepted.status != 200 || accepted.State != "accepted" {
			t.Fatalf("the next try after %s: %+v", key, accepted)
		}
		c.next(failure.outcome)
		if a := send(t, base, sms(key)); a.status != failure.status {
			t.Errorf("%s on an accepted key: %+v", key, a)
		}
		if a := state(t, base, key); a.status != 200 || a.State != "accepted" || a.ID != accepted.ID {
			t.Errorf("the accepted key after %s: %+v", key, a)
		}
	}
	if got := records(t, pool); len(got) != 2 {
		t.Errorf("stored %q", got)
	}
}

// Rows 3, 6, 12.
func TestAPermanentRefusalIsKeptForTheKey(t *testing.T) {
	t.Parallel()
	pool := database(t)
	c := &chosen{}
	base := serving(t, pool, provider.Options{Choose: c.choose})

	c.next(provider.Permanent)
	first := send(t, base, sms("refused"))
	if first.status != 422 || first.State != "refused" || first.Reason == "" {
		t.Fatalf("refused: %+v", first)
	}
	for _, outcome := range []provider.Outcome{provider.Normal, provider.Permanent, provider.Delayed, provider.Dropped} {
		c.next(outcome)
		if a := send(t, base, sms("refused")); a != first {
			t.Errorf("the repeat (%q): %+v, want %+v", outcome, a, first)
		}
	}
	if a := state(t, base, "refused"); a.status != 200 || a.State != "refused" || a.Reason != first.Reason {
		t.Errorf("state: %+v", a)
	}
	c.next(provider.Normal)
	other := sms("refused")
	other.Body = "other"
	if a := send(t, base, other); a.status != 409 {
		t.Errorf("another content after a refusal: %+v, want 409", a)
	}
	if a := state(t, base, "refused"); a.State != "refused" {
		t.Errorf("the record became %+v", a)
	}

	accepted := send(t, base, sms("accepted"))
	c.next(provider.Permanent)
	if a := send(t, base, sms("accepted")); a != accepted || a.status != 200 {
		t.Errorf("a refusal chosen for an accepted key: %+v, first %+v", a, accepted)
	}
}

// Row 13.
func TestADroppedRequestIsStoredAndNotAnswered(t *testing.T) {
	t.Parallel()
	pool := database(t)
	c := &chosen{}
	base := serving(t, pool, provider.Options{Choose: c.choose})

	c.next(provider.Dropped)
	if a, err := exchange("POST", base+"/messages", text(sms("k"))); err == nil {
		t.Fatalf("answered %+v", a)
	}
	stored := state(t, base, "k")
	if stored.status != 200 || stored.State != "accepted" {
		t.Fatalf("state of the dropped request: %+v", stored)
	}
	if a, err := exchange("POST", base+"/messages", text(sms("k"))); err == nil {
		t.Errorf("dropped again, answered %+v", a)
	}
	c.next(provider.Normal)
	if a := send(t, base, sms("k")); a.status != 200 || a.ID != stored.ID || a.At != stored.At {
		t.Errorf("the same key afterwards: %+v, stored %+v", a, stored)
	}
	// Only an accepted message is dropped.
	other := sms("k")
	other.Body = "other"
	c.next(provider.Dropped)
	if a := send(t, base, other); a.status != 409 {
		t.Errorf("another content: %+v", a)
	}
	if got := records(t, pool); len(got) != 1 {
		t.Errorf("stored %q", got)
	}
}

// Rows 7, 14.
func TestADelayedRequestIsStoredBeforeTheDelayAndHoldsNothing(t *testing.T) {
	t.Parallel()
	const delay = 1500 * time.Millisecond
	pool := database(t)
	c := &chosen{}
	own := reopened(t, pool, nil)
	server := httptest.NewServer(provider.New(own, provider.Options{Delay: delay, Choose: c.choose}))
	t.Cleanup(server.Close)
	base := server.URL

	c.next(provider.Delayed)
	done := make(chan answer, 1)
	start := time.Now()
	go func() {
		a, _ := exchange("POST", base+"/messages", text(sms("waited for")))
		done <- a
	}()
	// A client that gives up.
	impatient := &http.Client{Timeout: delay / 5}
	if _, err := impatient.Post(base+"/messages", "application/json", strings.NewReader(text(sms("given up")))); err == nil {
		t.Fatal("answered before the client gave up")
	}
	c.next(provider.Normal)
	for _, key := range []string{"waited for", "given up"} {
		if a := state(t, base, key); a.status != 200 || a.State != "accepted" {
			t.Errorf("state of %q during the delay: %+v", key, a)
		}
	}
	other := send(t, base, sms("other"))
	if other.status != 200 || time.Since(start) >= delay {
		t.Errorf("another request during the delay: %+v after %v", other, time.Since(start))
	}
	var open int
	err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND xact_start IS NOT NULL AND pid <> pg_backend_pid()`).Scan(&open)
	if err != nil || open != 0 || own.Stat().AcquiredConns() != 0 {
		t.Errorf("during the delay: %d transactions, %d connections taken %v", open, own.Stat().AcquiredConns(), err)
	}
	a := <-done
	if took := time.Since(start); a.status != 200 || took < delay {
		t.Errorf("the delayed answer: %+v after %v", a, took)
	}
}

// Row 15. Go's client repeats some requests whose connection drops by itself,
// past the limit and past what the sender checks before an attempt.
func TestTheHTTPClientOfGoDoesNotRepeatADroppedRequest(t *testing.T) {
	t.Parallel()
	pool := database(t)
	c := &chosen{}
	base := serving(t, pool, provider.Options{Choose: c.choose})
	own := &http.Client{Transport: &http.Transport{}, Timeout: 10 * time.Second}

	var reused bool
	post := func(key string) error {
		ctx := httptrace.WithClientTrace(context.Background(), &httptrace.ClientTrace{
			GotConn: func(info httptrace.GotConnInfo) { reused = info.Reused },
		})
		request, err := http.NewRequestWithContext(ctx, "POST", base+"/messages", strings.NewReader(text(sms(key))))
		if err != nil {
			t.Fatal(err)
		}
		response, err := own.Do(request)
		if err == nil {
			// Read to the end, so that the connection is kept.
			_, _ = response.Body.Read(make([]byte, 4096))
			_, _ = response.Body.Read(make([]byte, 1))
			response.Body.Close()
		}
		return err
	}
	if err := post("first"); err != nil {
		t.Fatal(err)
	}
	c.next(provider.Dropped)
	if err := post("dropped"); err == nil {
		t.Fatal("the client saw no error")
	}
	if !reused {
		t.Fatal("the connection was not reused: the test shows nothing")
	}
	var requests int
	err := pool.QueryRow(context.Background(), "SELECT count(*) FROM requests WHERE key = 'dropped'").Scan(&requests)
	if err != nil || requests != 1 {
		t.Errorf("%d requests arrived, want 1: %v", requests, err)
	}
}

// Row 9, the outcomes of the chosen errors.
func TestEveryChosenErrorIsRecorded(t *testing.T) {
	pool := database(t)
	c := &chosen{}
	base := serving(t, pool, provider.Options{Choose: c.choose})
	start := time.Now()

	for _, outcome := range []provider.Outcome{
		provider.Temporary, provider.Permanent, provider.Delayed, provider.Dropped, provider.RateLimited,
	} {
		c.next(outcome)
		exchange("POST", base+"/messages", text(sms(string(outcome))))
	}
	want := map[entry]int{
		{"sms", "temporary", "temporary", true}:       1,
		{"sms", "permanent", "refused", true}:         1,
		{"sms", "delayed", "delayed", true}:           1,
		{"sms", "dropped", "dropped", true}:           1,
		{"sms", "rate_limited", "rate_limited", true}: 1,
	}
	got := entries(t, pool, start)
	for e, n := range want {
		if got[e] != n {
			t.Errorf("%+v recorded %d times, want %d; all %v", e, got[e], n, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("recorded: %v", got)
	}
}

// Row 16: the draws.
func TestTheRatesAreDrawnAsOftenAsTheySay(t *testing.T) {
	t.Parallel()
	options, err := provider.ReadOptions(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	// The defaults of DECISIONS.md.
	want := provider.Rates{Temporary: 5, Delayed: 3, Permanent: 1, Dropped: 1, RateLimited: 0.2}
	if options.Rates != want || options.Delay != 2*time.Second || options.Choose != nil {
		t.Fatalf("defaults: %+v", options)
	}
	random := rand.New(rand.NewPCG(1, 2))
	got := map[provider.Outcome]int{}
	const draws = 10_000
	for range draws {
		got[options.Rates.Pick(random.Float64()*100)]++
	}
	for outcome, percent := range map[provider.Outcome]float64{
		provider.Temporary: 5, provider.Delayed: 3, provider.Permanent: 1,
		provider.Dropped: 1, provider.RateLimited: 0.2, provider.Normal: 89.8,
	} {
		share := float64(got[outcome]) * 100 / draws
		// Three standard deviations of a share over this many draws.
		if margin := 3 * math.Sqrt(percent*(100-percent)/draws); math.Abs(share-percent) > margin {
			t.Errorf("%q: %v%%, want %v%% ± %.2f", outcome, share, percent, margin)
		}
	}
}

// Row 16: each rate at 0 and at 100, through the handler.
func TestARateOf100AlwaysHappensAndARateOf0Never(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		rates  provider.Rates
		status int // 0: no answer
		state  string
		slow   bool
	}{
		{name: "all at 0", status: 200, state: "accepted"},
		{name: "temporary", rates: provider.Rates{Temporary: 100}, status: 503},
		{name: "permanent", rates: provider.Rates{Permanent: 100}, status: 422, state: "refused"},
		{name: "delayed", rates: provider.Rates{Delayed: 100}, status: 200, state: "accepted", slow: true},
		{name: "dropped", rates: provider.Rates{Dropped: 100}},
		{name: "random 429", rates: provider.Rates{RateLimited: 100}, status: 429},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			const delay = 300 * time.Millisecond
			base := serving(t, database(t), provider.Options{Rates: c.rates, Delay: delay})
			for i := range 20 {
				start := time.Now()
				a, err := exchange("POST", base+"/messages", text(sms(count(i))))
				if a.status != c.status || a.State != c.state || (err != nil) != (c.status == 0) {
					t.Fatalf("request %d: %+v %v", i, a, err)
				}
				if slow := time.Since(start) >= delay; slow != c.slow {
					t.Fatalf("request %d took %v", i, time.Since(start))
				}
				if c.slow && i == 2 {
					return
				}
			}
		})
	}
}

// Row 16: unusable settings.
func TestUnusableSettingsNameTheirVariable(t *testing.T) {
	t.Parallel()
	rates := []string{
		"PROVIDER_TEMPORARY_ERROR_PERCENT", "PROVIDER_PERMANENT_ERROR_PERCENT", "PROVIDER_DELAY_PERCENT",
		"PROVIDER_DROPPED_PERCENT", "PROVIDER_RATE_LIMIT_PERCENT",
	}
	read := func(values map[string]string) (provider.Options, error) {
		return provider.ReadOptions(func(name string) string { return values[name] })
	}
	for _, name := range append(slices.Clone(rates), "PROVIDER_DELAY") {
		for _, value := range []string{"-1", "100.1", "abc", "NaN", "+Inf", "5%", " 5"} {
			if name == "PROVIDER_DELAY" && (value == "100.1" || value == "-1") {
				value = "-1s"
			}
			if _, err := read(map[string]string{name: value}); err == nil || !strings.HasPrefix(err.Error(), name) {
				t.Errorf("%s=%q: %v", name, value, err)
			}
		}
	}
	// More than 100 in all: the others keep their defaults.
	if _, err := read(map[string]string{rates[0]: "96"}); err == nil || !strings.Contains(err.Error(), rates[0]) {
		t.Errorf("sum over 100: %v", err)
	}
	all := map[string]string{}
	for _, name := range rates {
		all[name] = "20.1"
	}
	if _, err := read(all); err == nil || !strings.Contains(err.Error(), rates[4]) {
		t.Errorf("sum of 100.5: %v", err)
	}

	for _, name := range rates {
		all[name] = "0"
	}
	all[rates[0]], all["PROVIDER_DELAY"] = "100", "11s"
	got, err := read(all)
	if err != nil || got.Rates != (provider.Rates{Temporary: 100}) || got.Delay != 11*time.Second {
		t.Errorf("one rate at 100: %+v %v", got, err)
	}
}
