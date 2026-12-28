package provider_test

import (
	"testing"
	"time"

	"campaign-composer/internal/provider"
)

// Rows 5, 10. The channel is free for the others also while the request of a
// provider with a silent database is still undecided, not only after the server
// has ended its transaction. Not parallel: the answer is timed.
func TestAnUndecidedRequestOfASilentProviderDoesNotKeepTheChannelShut(t *testing.T) {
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
			first := later(base, "k")
			time.Sleep(500 * time.Millisecond)
			start := time.Now()
			a := send(t, direct, sms("next"))
			if took := time.Since(start); a.status != 200 || took > time.Second {
				t.Errorf("write %d silent (forwarded %v): the next request got %d after %v",
					n, forward, a.status, took.Round(time.Millisecond))
			}
			hit := p.close()
			<-first
			if !hit {
				break
			}
		}
	}
}
