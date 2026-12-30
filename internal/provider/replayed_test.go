package provider_test

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/provider"
)

// The 200 to a message that was already accepted says so in a header.

// marked returns the status of a request and its Idempotent-Replayed header;
// status 0 stands for no answer.
func marked(t *testing.T, method, address, body string) (int, []string) {
	t.Helper()
	request, err := http.NewRequest(method, address, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, nil
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	return response.StatusCode, response.Header.Values("Idempotent-Replayed")
}

// marks sends a request and checks its status and whether it is marked.
func marks(t *testing.T, name, method, address, body string, status int, replayed bool) {
	t.Helper()
	want := []string(nil)
	if replayed {
		want = []string{"true"}
	}
	if got, header := marked(t, method, address, body); got != status || !slices.Equal(header, want) {
		t.Errorf("%s: %d %q, want %d %q", name, got, header, status, want)
	}
}

func TestOnlyARepeatOfAnAcceptedMessageIsMarkedReplayed(t *testing.T) {
	t.Parallel()
	for channel, m := range map[string]func(string) provider.Message{"sms": sms, "email": email} {
		t.Run(channel, func(t *testing.T) {
			t.Parallel()
			pool := database(t)
			c := &chosen{}
			options := provider.Options{Choose: c.choose, Delay: 100 * time.Millisecond}
			base := serving(t, pool, options)
			post := func(name, to, key string, status int, replayed bool) {
				t.Helper()
				marks(t, name, "POST", to+"/messages", text(m(key)), status, replayed)
			}

			post("the first", base, "k", 200, false)
			post("a repeat", base, "k", 200, true)
			post("another repeat", base, "k", 200, true)
			post("to another provider, as after a restart", serving(t, pool, options), "k", 200, true)

			for _, later := range []struct {
				outcome provider.Outcome
				status  int
			}{{provider.Temporary, 503}, {provider.RateLimited, 429}, {provider.Permanent, 200}, {provider.Delayed, 200}} {
				c.next(later.outcome)
				post("a repeat drawn "+string(later.outcome), base, "k", later.status, later.status == 200)
			}

			// A first try that stores nothing.
			for outcome, status := range map[provider.Outcome]int{provider.Temporary: 503, provider.RateLimited: 429} {
				c.next(outcome)
				post("a first try "+string(outcome), base, string(outcome), status, false)
				c.next(provider.Normal)
				post("the first acceptance after "+string(outcome), base, string(outcome), 200, false)
				post("its repeat", base, string(outcome), 200, true)
			}

			// A first try that stores the message.
			c.next(provider.Dropped)
			post("dropped", base, "dropped", 0, false)
			c.next(provider.Delayed)
			post("delayed", base, "delayed", 200, false)
			c.next(provider.Normal)
			post("the repeat of a dropped one", base, "dropped", 200, true)
			post("the repeat of a delayed one", base, "delayed", 200, true)

			c.next(provider.Permanent)
			post("refused", base, "refused", 422, false)
			post("refused again", base, "refused", 422, false)
			other := m("k")
			other.Body = "other"
			marks(t, "another content", "POST", base+"/messages", text(other), 409, false)
			marks(t, "an unusable request", "POST", base+"/messages", "{}", 400, false)
			marks(t, "the state", "GET", base+"/messages/k", "", 200, false)
			marks(t, "a cancel of it", "POST", base+"/messages/k/cancel", "", 200, false)
			marks(t, "a new cancel", "POST", base+"/messages/off/cancel", "", 200, false)
			marks(t, "the same cancel", "POST", base+"/messages/off/cancel", "", 200, false)
			c.next(provider.Normal)
			post("a cancelled key", base, "off", 410, false)
		})
	}
}

// Not parallel: it is a test of the limit.
func TestARepeatOverTheLimitIsNotMarkedReplayed(t *testing.T) {
	base := serving(t, database(t), provider.Options{})

	marks(t, "the first", "POST", base+"/messages", text(sms("k")), 200, false)
	marks(t, "a repeat", "POST", base+"/messages", text(sms("k")), 200, true)
	if got := burst(t, []string{base}, of("sms", "a", 98)); got[200] != 98 {
		t.Fatalf("98 more: %v", got)
	}
	marks(t, "a repeat over the limit", "POST", base+"/messages", text(sms("k")), 429, false)
}

func TestOfTheSameMessagesAtOnceExactlyOneIsNotMarkedReplayed(t *testing.T) {
	t.Parallel()
	for _, providers := range []int{1, 2} {
		t.Run(count(providers), func(t *testing.T) {
			t.Parallel()
			pool := database(t)
			bases := []string{serving(t, pool, provider.Options{})}
			if providers == 2 {
				bases = append(bases, serving(t, pool, provider.Options{}))
			}
			var wg sync.WaitGroup
			var mu sync.Mutex
			got := map[string]int{}
			for i := range 60 {
				wg.Go(func() {
					status, header := marked(t, "POST", bases[i%len(bases)]+"/messages", text(sms("k")))
					mu.Lock()
					defer mu.Unlock()
					got[count(status)+" "+strings.Join(header, ",")]++
				})
			}
			wg.Wait()
			if got["200 "] != 1 || got["200 true"] != 59 {
				t.Errorf("60 at once: %v, want 1 unmarked and 59 marked", got)
			}
		})
	}
}
