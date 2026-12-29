package provider_test

import (
	"net/http"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/provider"
)

// The limit is judged by the clock of the machine: the clock of the database may
// be set either way. These are tests of the limit and do not run beside each
// other.

// sinceBoot reads the clock the provider settles by (CLOCK_BOOTTIME).
func sinceBoot(t *testing.T) time.Duration {
	t.Helper()
	var now syscall.Timespec
	if _, _, errno := syscall.Syscall(syscall.SYS_CLOCK_GETTIME, 7, uintptr(unsafe.Pointer(&now)), 0); errno != 0 {
		t.Fatal(errno)
	}
	return time.Duration(now.Nano())
}

// span is when an accepted message was sent and when its answer was back: it was
// delivered in between.
type span struct{ sent, got time.Time }

// timed is burst, and notes the spans of the accepted messages.
func timed(t *testing.T, bases []string, messages []provider.Message, accepted *[]span) map[int]int {
	t.Helper()
	statuses := map[int]int{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, m := range messages {
		wg.Go(func() {
			<-start
			sent := time.Now()
			a, err := exchange("POST", bases[i%len(bases)]+"/messages", text(m))
			if err != nil {
				t.Errorf("send %s: %v", m.Key, err)
			}
			mu.Lock()
			defer mu.Unlock()
			statuses[a.status]++
			if a.status == 200 {
				*accepted = append(*accepted, span{sent, time.Now()})
			}
		})
	}
	close(start)
	wg.Wait()
	return statuses
}

// certainlyInOneSecond returns the most messages that were certainly delivered
// within one second.
func certainlyInOneSecond(all []span) (most int) {
	slices.SortFunc(all, func(a, b span) int { return a.sent.Compare(b.sent) })
	for i, from := range all {
		n := 0
		for _, s := range all[i:] {
			if s.got.Sub(from.sent) <= time.Second {
				n++
			}
		}
		most = max(most, n)
	}
	return most
}

func TestAClockSetEitherWayShutsTheChannelForNoMoreAndNoLessThanASecond(t *testing.T) {
	for _, providers := range []int{1, 2} {
		for _, jump := range []string{"-1 hour", "1 hour"} {
			t.Run(count(providers)+" providers, "+jump, func(t *testing.T) {
				pool := database(t)
				ownClock(t, pool)
				var bases []string
				for range providers {
					bases = append(bases, serving(t, pool, provider.Options{}))
				}
				channels := []string{"sms", "email"}
				both := func(prefix string, n int) (all []provider.Message) {
					for _, channel := range channels {
						all = append(all, of(channel, channel+" "+prefix, n)...)
					}
					return all
				}
				accepted := map[string]*[]span{"sms": {}, "email": {}}
				burstBoth := func(prefix string, n int) map[string]map[int]int {
					got := map[string]map[int]int{}
					var mu sync.Mutex
					var wg sync.WaitGroup
					for _, channel := range channels {
						wg.Go(func() {
							statuses := timed(t, bases, of(channel, channel+" "+prefix, n), accepted[channel])
							mu.Lock()
							defer mu.Unlock()
							got[channel] = statuses
						})
					}
					wg.Wait()
					return got
				}

				start := time.Now()
				for channel, got := range burstBoth("a", 100) {
					if got[200] != 100 {
						t.Fatalf("%s: 100 before: %v", channel, got)
					}
				}
				run(t, pool, "UPDATE clock SET ahead = $1::interval", jump)
				// One to each provider on each channel.
				for i, m := range both("still shut", providers) {
					if a := send(t, bases[i%providers], m); a.status != http.StatusTooManyRequests {
						t.Errorf("%s right after the jump, %v after the first: %+v, want 429",
							m.Channel, time.Since(start), a)
					}
				}
				time.Sleep(1100 * time.Millisecond)
				for channel, got := range burstBoth("b", 100) {
					if got[200] != 100 {
						t.Errorf("%s: 100 after 1.1 s: %v, want 100 accepted", channel, got)
					}
				}
				for _, channel := range channels {
					if n := certainlyInOneSecond(*accepted[channel]); n > 100 {
						t.Errorf("%s: %d delivered within one second", channel, n)
					}
				}
			})
		}
	}
}

// ofTheLastBoot records 100 messages of another boot, dated from now on the
// clock of the database.
func ofTheLastBoot(t *testing.T, pool *pgxpool.Pool, channel, from string) {
	t.Helper()
	run(t, pool, `INSERT INTO requests (at, channel, passed, boot, outcome)
		SELECT clock_timestamp() + $2::interval, $1, true, 'another boot', 'accepted'
		FROM generate_series(1, 100)`, channel, from)
}

// The clock was set back while the machine was down.
func TestMessagesOfAnotherBootDatedAheadDoNotShutTheChannel(t *testing.T) {
	for _, channel := range []string{"sms", "email"} {
		t.Run(channel, func(t *testing.T) {
			pool := database(t)
			base := serving(t, pool, provider.Options{})
			ofTheLastBoot(t, pool, channel, "1 hour")

			m := of(channel, "after", 150)
			if a := send(t, base, m[0]); a.status != http.StatusOK {
				t.Fatalf("after 100 of another boot, 1 h ahead: %+v, want 200", a)
			}
			// And the limit holds on: they are not a way past it.
			if got := burst(t, []string{base}, m[1:]); got[200] != 99 {
				t.Errorf("149 more: %v, want 99 accepted", got)
			}
		})
	}
}

func TestMessagesOfAnotherBootHalfASecondOldStillShutTheChannel(t *testing.T) {
	for _, channel := range []string{"sms", "email"} {
		pool := database(t)
		base := serving(t, pool, provider.Options{})
		ofTheLastBoot(t, pool, channel, "-500 milliseconds")

		m := of(channel, "after", 2)
		if a := send(t, base, m[0]); a.status != http.StatusTooManyRequests {
			t.Errorf("%s: 100 of another boot, 0.5 s old: %+v, want 429", channel, a)
		}
		time.Sleep(600 * time.Millisecond)
		if a := send(t, base, m[1]); a.status != http.StatusOK {
			t.Errorf("%s: 1.1 s after them: %+v, want 200", channel, a)
		}
	}
}

// The same second, to its end: the clock of the database stands still.
func TestMessagesOfAnotherBootShutTheChannelForAWholeSecond(t *testing.T) {
	for _, c := range []struct {
		dated  string
		status int
	}{
		{"-1 second", http.StatusTooManyRequests},
		{"-1000001 microseconds", http.StatusOK},
		{"0", http.StatusTooManyRequests},
		{"1 microsecond", http.StatusOK}, // ahead: the clock was set back
	} {
		pool := database(t)
		base := clocked(t, pool, `SELECT stands_at FROM public.clock`)
		run(t, pool, `INSERT INTO requests (at, channel, passed, boot, outcome)
			SELECT timestamptz '2030-01-01' + $1::interval, 'sms', true, 'another boot', 'accepted'
			FROM generate_series(1, 100)`, c.dated)
		if a := send(t, base, sms("after")); a.status != c.status {
			t.Errorf("100 of another boot dated %s: %+v, want %d", c.dated, a, c.status)
		}
	}
}
