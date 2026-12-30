package provider_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/provider"
)

// A key can be cancelled: what was not delivered then never is.

func cancel(t *testing.T, base, key string) answer {
	t.Helper()
	a, err := exchange("POST", base+"/messages/"+url.PathEscape(key)+"/cancel", "")
	if err != nil {
		t.Errorf("cancel %q: %v", key, err)
	}
	return a
}

// delivered says how many messages of the key were delivered.
func delivered(t *testing.T, pool *pgxpool.Pool, key string) (n int) {
	t.Helper()
	err := pool.QueryRow(context.Background(),
		"SELECT count(*) FROM messages WHERE key = $1 AND state = 'accepted'", key).Scan(&n)
	if err != nil {
		t.Errorf("delivered %q: %v", key, err)
	}
	return n
}

// recordedAs returns the recorded requests of a key, as outcome to number, and
// how many of them passed the limit.
func recordedAs(t *testing.T, pool *pgxpool.Pool, key string) (outcomes map[string]int, passed int) {
	t.Helper()
	outcomes = map[string]int{}
	rows, err := pool.Query(context.Background(),
		"SELECT outcome, passed FROM requests WHERE coalesce(key, '') = $1", key)
	if err != nil {
		t.Fatal(err)
	}
	var outcome string
	var did bool
	if _, err := pgx.ForEachRow(rows, []any{&outcome, &did}, func() error {
		outcomes[outcome]++
		if did {
			passed++
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return outcomes, passed
}

// whole returns the status and the body of an answer as they are.
func whole(t *testing.T, base string, m provider.Message) (int, string) {
	t.Helper()
	response, err := client.Post(base+"/messages", "application/json", strings.NewReader(text(m)))
	if err != nil {
		t.Errorf("send %s: %v", m.Key, err)
		return 0, ""
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Errorf("send %s: %v", m.Key, err)
	}
	return response.StatusCode, strings.TrimSpace(string(body))
}

// A key without a record is cancelled, whatever would be drawn for a message,
// once or many times. An accepted or refused one stays what it is.
func TestCancelSaysWhatBecameOfTheKey(t *testing.T) {
	t.Parallel()
	pool := database(t)
	c := &chosen{}
	base := serving(t, pool, provider.Options{Choose: c.choose})
	other := serving(t, pool, provider.Options{})

	for _, outcome := range []provider.Outcome{provider.Normal, provider.Temporary, provider.Permanent,
		provider.Delayed, provider.Dropped, provider.RateLimited} {
		c.next(outcome)
		key := "7:12/new ?" + string(outcome)
		first := cancel(t, base, key)
		again := cancel(t, other, key)
		if first.status != 200 || first.State != "cancelled" || again != first {
			t.Errorf("a new key (%q): %+v, again %+v, want 200 cancelled", outcome, first, again)
		}
		if a := state(t, base, key); a.status != 200 || a.State != "cancelled" {
			t.Errorf("state of a cancelled key: %+v", a)
		}
		got, passed := recordedAs(t, pool, key)
		if got["cancelled"] != 2 || got["found"] != 1 || len(got) != 2 || passed != 0 {
			t.Errorf("2 cancels and 1 question recorded as %v, %d passed", got, passed)
		}
	}

	var wg sync.WaitGroup
	answers := make([]answer, 20)
	for i := range answers {
		wg.Go(func() { answers[i] = cancel(t, []string{base, other}[i%2], "at once") })
	}
	wg.Wait()
	for _, a := range answers {
		if a.status != 200 || a.State != "cancelled" || a != answers[0] {
			t.Errorf("20 at once: %+v and %+v", answers[0], a)
			break
		}
	}
	if got, _ := recordedAs(t, pool, "at once"); got["cancelled"] != 20 || len(got) != 1 {
		t.Errorf("20 cancels recorded as %v", got)
	}

	for _, existing := range []struct {
		outcome provider.Outcome
		state   string
	}{{provider.Normal, "accepted"}, {provider.Permanent, "refused"}} {
		c.next(existing.outcome)
		send(t, base, sms(existing.state))
		want := state(t, base, existing.state)
		for range 2 {
			if a := cancel(t, base, existing.state); a.status != 200 || a != want || a.State != existing.state {
				t.Errorf("cancel of an %s key: %+v, want %+v", existing.state, a, want)
			}
		}
		if a := state(t, base, existing.state); a != want {
			t.Errorf("the %s key became %+v", existing.state, a)
		}
		c.next(provider.Normal)
		if a := send(t, base, sms(existing.state)); a.State != existing.state || a.status == http.StatusGone {
			t.Errorf("the repeat of a %s key after a cancel: %+v", existing.state, a)
		}
		if got, _ := recordedAs(t, pool, existing.state); got["found"] != 4 || got["cancelled"] != 0 {
			t.Errorf("%s: 2 cancels and 2 questions recorded as %v, want 4 found", existing.state, got)
		}
	}
}

func TestCancelOfAnUnusableKeyRecordsNoMessage(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	keys := map[string]string{
		"too long": strings.Repeat("k", 201), "a zero byte": "k\x00", "not UTF-8": "k\xff", "unreadable": "k\ufffd",
	}
	for name, key := range keys {
		if a := cancel(t, base, key); a.status != 400 {
			t.Errorf("%s: %+v, want 400", name, a)
		}
	}
	if got := records(t, pool); len(got) != 0 {
		t.Errorf("stored %q", got)
	}
	if got, passed := recordedAs(t, pool, ""); got["invalid"] != len(keys) || len(got) != 1 || passed != 0 {
		t.Errorf("recorded as %v, %d passed, want %d invalid", got, passed, len(keys))
	}
	if a := cancel(t, base, strings.Repeat("k", 200)); a.status != 200 || a.State != "cancelled" {
		t.Errorf("a key of 200 bytes: %+v", a)
	}
}

// A provider that cannot write must not say that a key is cancelled.
func TestACancelThatCannotBeStoredIsNotConfirmed(t *testing.T) {
	t.Parallel()
	pool := database(t)
	readOnly := reopened(t, pool, func(c *pgxpool.Config) {
		c.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	})
	server := httptest.NewServer(provider.New(readOnly, provider.Options{}))
	t.Cleanup(server.Close)

	if a := cancel(t, server.URL, "k"); a.status != http.StatusServiceUnavailable || a.State != "" {
		t.Errorf("nothing can be written: %+v, want 503", a)
	}
	base := serving(t, pool, provider.Options{})
	if a := send(t, base, sms("k")); a.status != 200 {
		t.Errorf("afterwards: %+v, want 200", a)
	}
}

// 410, whatever is sent with the key, to whichever provider.
func TestAMessageWithACancelledKeyIsGone(t *testing.T) {
	t.Parallel()
	pool := database(t)
	c := &chosen{}
	options := provider.Options{Choose: c.choose, Delay: 100 * time.Millisecond}
	base := serving(t, pool, options)
	if a := cancel(t, base, "k"); a.status != 200 {
		t.Fatalf("cancel: %+v, want 200", a)
	}
	changed := sms("k")
	changed.Body = "other"
	gone := 0
	check := func(base string, outcome provider.Outcome) {
		t.Helper()
		c.next(outcome)
		for _, m := range []provider.Message{sms("k"), sms("k"), changed, email("k")} {
			status, body := whole(t, base, m)
			switch outcome {
			case provider.Temporary:
				if status != 503 {
					t.Errorf("%q: %d %s, want 503", outcome, status, body)
				}
			case provider.RateLimited:
				if status != 429 {
					t.Errorf("%q: %d %s, want 429", outcome, status, body)
				}
			default:
				gone++
				if status != 410 || body != `{"state":"cancelled"}` {
					t.Errorf("%q, %s %q: %d %s, want 410 cancelled", outcome, m.Channel, m.Body, status, body)
				}
			}
		}
	}
	for _, outcome := range []provider.Outcome{provider.Normal, provider.Temporary, provider.Permanent,
		provider.Delayed, provider.Dropped, provider.RateLimited} {
		check(base, outcome)
	}
	check(serving(t, pool, options), provider.Normal) // as after a restart
	if n := delivered(t, pool, "k"); n != 0 {
		t.Errorf("%d delivered", n)
	}
	if a := state(t, base, "k"); a.status != 200 || a.State != "cancelled" {
		t.Errorf("state: %+v", a)
	}
	if got, _ := recordedAs(t, pool, "k"); got["gone"] != gone {
		t.Errorf("%d answered 410, recorded as %v", gone, got)
	}
}

// Not parallel: it is a test of the limit.
func TestCancelsDoNotCountForTheLimitAndGoneMessagesDo(t *testing.T) {
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	var wg sync.WaitGroup
	var confirmed atomic.Int32
	for i := range 150 {
		wg.Go(func() {
			if cancel(t, base, "c "+count(i)).status == 200 {
				confirmed.Add(1)
			}
		})
	}
	wg.Wait()
	if n := confirmed.Load(); n != 150 {
		t.Errorf("%d of 150 cancels answered 200", n)
	}
	if got := burst(t, []string{base}, append(of("sms", "a", 100), of("email", "b", 100)...)); got[200] != 200 {
		t.Fatalf("100 on each channel after 150 cancels: %v", got)
	}
	// A full channel does not stop a cancel.
	if a := cancel(t, base, "full"); a.status != 200 || a.State != "cancelled" {
		t.Errorf("cancel while full: %+v", a)
	}
	time.Sleep(1100 * time.Millisecond)
	if got := burst(t, []string{base}, slices.Repeat([]provider.Message{sms("full")}, 100)); got[410] != 100 {
		t.Fatalf("100 with a cancelled key: %v, want 410", got)
	}
	if a := send(t, base, sms("another")); a.status != 429 {
		t.Errorf("after 100 gone messages: %+v, want 429", a)
	}
}

// decided sends and cancels one key and says that exactly one of the two holds.
type decided struct {
	message   provider.Message
	sent, off answer
}

func (d decided) check(t *testing.T, pool *pgxpool.Pool, base string) (accepted bool) {
	t.Helper()
	key := d.message.Key
	want, n := "cancelled", 0
	if d.sent.status == 200 {
		want, n = "accepted", 1
	} else if d.sent.status != 410 {
		t.Errorf("%s: the message got %+v, want 200 or 410", key, d.sent)
		return false
	}
	later := cancel(t, base, key)
	if d.off.status != 200 || d.off.State != want || later.State != want || delivered(t, pool, key) != n {
		t.Errorf("%s: message %d, cancel %d %q, later %q, %d delivered",
			key, d.sent.status, d.off.status, d.off.State, later.State, delivered(t, pool, key))
	}
	return n == 1
}

// race sends m after sendAfter and cancels its key after cancelAfter.
func race(t *testing.T, send, stop string, m provider.Message, sendAfter, cancelAfter time.Duration) decided {
	d := decided{message: m}
	var wg sync.WaitGroup
	wg.Go(func() {
		time.Sleep(sendAfter)
		var err error
		if d.sent, err = exchange("POST", send+"/messages", text(m)); err != nil {
			t.Errorf("send %s: %v", m.Key, err)
		}
	})
	wg.Go(func() {
		time.Sleep(cancelAfter)
		d.off = cancel(t, stop, m.Key)
	})
	wg.Wait()
	return d
}

func TestACancelAndAMessageAtTheSameTimeAgree(t *testing.T) {
	t.Parallel()
	for _, providers := range []int{1, 2} {
		t.Run(count(providers), func(t *testing.T) {
			t.Parallel()
			pool := database(t)
			bases := []string{serving(t, pool, provider.Options{})}
			if providers == 2 {
				bases = append(bases, serving(t, pool, provider.Options{}))
			}
			all := make([]decided, 90)
			var wg sync.WaitGroup
			for i, m := range append(of("sms", "s", 45), of("email", "e", 45)...) {
				wg.Go(func() {
					// A third each: the cancel first, the message first, both at once.
					head := []time.Duration{-150 * time.Millisecond, 150 * time.Millisecond, 0}[i%3]
					all[i] = race(t, bases[i%len(bases)], bases[(i+1)%len(bases)], m, max(-head, 0), max(head, 0))
				})
			}
			wg.Wait()
			accepted := 0
			for _, d := range all {
				if d.check(t, pool, bases[0]) {
					accepted++
				}
				if t.Failed() {
					return // one wrong key is enough to read
				}
			}
			if accepted == 0 || accepted == len(all) {
				t.Errorf("%d of %d accepted: want some of each kind", accepted, len(all))
			}
		})
	}
}

// The cancel comes while the commit of the message is under way, and the other
// way round.
func TestACancelAndAMessageAgreeAlsoWithASlowCommit(t *testing.T) {
	t.Parallel()
	for _, providers := range []int{1, 2} {
		t.Run(count(providers), func(t *testing.T) {
			t.Parallel()
			pool := database(t)
			slowCommits(t, pool)
			a := serving(t, pool, provider.Options{})
			b := a
			if providers == 2 {
				b = serving(t, pool, provider.Options{})
			}
			var sendFirst, cancelFirst decided
			var wg sync.WaitGroup
			wg.Go(func() { sendFirst = race(t, a, b, sms("slow sent"), 0, 500*time.Millisecond) })
			wg.Go(func() { cancelFirst = race(t, a, b, email("slow cancelled"), 500*time.Millisecond, 0) })
			wg.Wait()
			if !sendFirst.check(t, pool, a) {
				t.Errorf("sent 500 ms before the cancel: %+v", sendFirst.sent)
			}
			if cancelFirst.check(t, pool, a) {
				t.Errorf("cancelled 500 ms before it was sent: %+v", cancelFirst.sent)
			}
		})
	}
}

// The cancel comes while a request for the key waits inside the provider, where
// the database knows nothing of it.
func TestACancelAndAQueuedMessageAgree(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	release := channelHeld(t, pool, "sms")
	first := later(base, "first")
	time.Sleep(300 * time.Millisecond)
	queued := later(base, "queued")
	time.Sleep(300 * time.Millisecond)
	stopped := make(chan answer, 1)
	go func() { stopped <- cancel(t, base, "queued") }()
	time.Sleep(500 * time.Millisecond)
	release()
	<-first
	decided{message: sms("queued"), sent: <-queued, off: <-stopped}.check(t, pool, base)
}

// The write of a message reaches the database after its key was cancelled.
func TestTheLateWriteOfAMessageDoesNotPassACancel(t *testing.T) {
	t.Parallel()
	pool := database(t)
	p, dead := keptBack(t, pool)
	if got := send(t, dead, sms("warm")); got.status != 200 {
		t.Fatal(got)
	}
	p.arm(2) // the write that judges
	gaveUp := later(dead, "late")
	time.Sleep(time.Second)
	fresh := serving(t, pool, provider.Options{})
	if a := cancel(t, fresh, "late"); a.status != 200 || a.State != "cancelled" {
		t.Errorf("cancel: %+v, want 200 cancelled", a)
	}
	if !p.late() {
		t.Fatal("no write was kept")
	}
	<-gaveUp
	time.Sleep(300 * time.Millisecond)
	if n := delivered(t, pool, "late"); n != 0 {
		t.Errorf("%d delivered after the cancel", n)
	}
	if a := send(t, fresh, sms("late")); a.status != http.StatusGone {
		t.Errorf("sent again: %+v, want 410", a)
	}
}
