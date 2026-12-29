package sending_test

// What tests of requests that stay in the network and arrive late share.

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// comes waits up to 10 s for condition and says whether it came, so that the
// caller can say what is there instead.
func (r running) comes(condition func() bool) bool {
	r.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !condition(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			return false
		}
	}
	return true
}

// delivered is how many messages the provider has accepted.
func (w world) delivered(records *pgxpool.Pool) (n int) {
	w.t.Helper()
	if err := records.QueryRow(w.t.Context(), "SELECT count(*) FROM messages WHERE state = 'accepted'").Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// arrivesLate waits until the 5 messages held in network are closed as want,
// then lets the held requests arrive: the provider delivers none.
func (r running) arrivesLate(w world, network *relay, records *pgxpool.Pool, d *door, want string) {
	r.t.Helper()
	if !r.comes(func() bool { return w.states() == want && questions(d) >= 5 }) {
		r.t.Errorf("before they arrive: %s after %d cancels; want %s after 5", w.states(), questions(d), want)
	}
	if n := postCount(d); n != 0 {
		r.t.Errorf("%d messages arrived before the held ones were let through", n)
	}
	network.deliver()
	r.until("they arrive", func() bool {
		var n int
		err := records.QueryRow(r.t.Context(),
			"SELECT count(*) FROM requests WHERE outcome IN ('accepted', 'gone')").Scan(&n)
		return err == nil && n == 5
	})
	if got, n := w.states(), w.delivered(records); got != want || n != 0 {
		r.t.Errorf("%s, %d delivered; want %s, 0", got, n, want)
	}
	w.agrees(records)
}
