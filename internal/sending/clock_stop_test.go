package sending_test

import (
	"net/http"
	"testing"
	"time"

	"campaign-composer/internal/sending"
)

// After the signal to stop the clock goes on while a request is unanswered.
func TestTheClockGoesOnAfterAStopWhileARequestWaits(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 1)
	w.campaign(1, 1, one)
	release := make(chan struct{})
	d := open(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		<-release
		accepted.ServeHTTP(rw, r)
	}))
	r := start(t, w.workerPool(8), d.url, sending.Options{Timeout: 9 * time.Second})
	answer := func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}
	t.Cleanup(answer) // before the stop and the close of the server
	r.until("the request", func() bool { return d.count() == 1 })

	r.cancel()
	time.Sleep(time.Second)
	const seen = "SELECT seen_at FROM steady_clock"
	before := w.text(seen)
	moved := false
	for end := time.Now().Add(3 * time.Second); !moved && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		moved = w.text(seen) != before
	}
	if w.answered() {
		t.Fatal("the request has its result already")
	}
	if !moved {
		t.Error("the clock stands still while a request is unanswered after the stop")
	}
	answer()
	r.returns()
	if got := w.states(); got != "sent 1" {
		t.Errorf("states %s, want sent 1", got)
	}
}
