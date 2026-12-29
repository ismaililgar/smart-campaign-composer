package sending_test

// A 429 makes its channel wait, for every sender.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/db"
	"campaign-composer/internal/sending"
)

// Row 4: Retry-After in both forms. A date is measured against the Date of the
// same answer, so the clock of the sender does not matter. At least 1 s, 5 s
// without a usable value.
func TestRetryAfterSaysHowLongTheChannelWaits(t *testing.T) {
	t.Parallel()
	const absent = "absent"
	seconds := func(value string) func(http.Header) {
		return func(h http.Header) {
			if value != absent {
				h.Set("Retry-After", value)
			}
		}
	}
	// date answers with a Retry-After that is that long after the Date of the
	// answer, by a clock that is off by that much.
	date := func(off, after time.Duration) func(http.Header) {
		return func(h http.Header) {
			at := time.Now().Add(off).UTC().Truncate(time.Second)
			h.Set("Date", at.Format(http.TimeFormat))
			h.Set("Retry-After", at.Add(after).Format(http.TimeFormat))
		}
	}
	// bare answers with the date that far from now, and dateHeader as its Date.
	bare := func(after time.Duration, dateHeader string) func(http.Header) {
		return func(h http.Header) {
			if dateHeader == absent {
				h["Date"] = nil // the server sends none
			} else {
				h.Set("Date", dateHeader)
			}
			h.Set("Retry-After", time.Now().Add(after).UTC().Format(http.TimeFormat))
		}
	}
	for name, c := range map[string]struct {
		header    func(http.Header)
		low, high float64 // seconds
	}{
		"1":       {seconds("1"), 1, 1},
		"3":       {seconds("3"), 3, 3},
		"30":      {seconds("30"), 30, 30},
		"0":       {seconds("0"), 1, 1},
		"missing": {seconds(absent), 5, 5},
		"empty":   {seconds(""), 5, 5},
		"words":   {seconds("in a while"), 5, 5},
		// Not a number of seconds by HTTP: malformed.
		"negative":   {seconds("-3"), 5, 5},
		"a fraction": {seconds("1.5"), 5, 5},

		"a date":                              {date(0, 8*time.Second), 8, 8},
		"a date, the provider an hour ahead":  {date(time.Hour, 8*time.Second), 8, 8},
		"a date, the provider an hour behind": {date(-time.Hour, 8*time.Second), 8, 8},
		"a date equal to Date":                {date(0, 0), 1, 1},
		"a date before Date":                  {date(0, -time.Minute), 1, 1},
		"a date without Date":                 {bare(8*time.Second, absent), 7, 8},
		"a date with a Date that is no date":  {bare(8*time.Second, "yesterday"), 7, 8},
		"a past date without Date":            {bare(-time.Hour, absent), 1, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			d := open(t, first(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
				c.header(rw.Header())
				rw.WriteHeader(http.StatusTooManyRequests)
				io.WriteString(rw, `{"error":"too many requests"}`)
			}), accepted))
			r := w.send(d.url)
			r.until("an outcome", w.answered)
			time.Sleep(200 * time.Millisecond)
			// It begins between the arrival of the request and the end of the attempt,
			// however long either took.
			const wait = `SELECT round(extract(epoch FROM s.blocked_until - $1::timestamptz), 3) || ' s after the arrival, ' ||
				round(extract(epoch FROM s.blocked_until - a.ended_at), 3) || ' s after the end'
				FROM send_slots s, attempts a WHERE s.channel = 'sms' AND a.number = 1`
			arrived := d.arrivals()[0].at
			got := w.text(wait, arrived)
			if got == "" {
				t.Fatal("the channel does not wait")
			}
			if w.text(`SELECT s.blocked_until BETWEEN $1::timestamptz + make_interval(secs => $2::float8 - 0.05)
					AND a.ended_at + make_interval(secs => $3::float8 + 0.05)
				FROM send_slots s, attempts a WHERE s.channel = 'sms' AND a.number = 1`, arrived, c.low, c.high) != "true" {
				t.Errorf("the channel waits until %s, want %v to %v", got, c.low, c.high)
			}
			if w.text("SELECT count(*) FROM send_slots WHERE channel = 'email' AND blocked_until > clock_timestamp()") != "0" {
				t.Error("the other channel waits too")
			}
		})
	}
}

// Row 5: four senders, one 429 with 3 s on SMS. Not in parallel: it measures the
// limit.
func TestAChannelThatWaitsGetsNoRequestWhileTheOtherGoesOn(t *testing.T) {
	const each = 300
	const wait = 3 * time.Second
	w := newWorld(t, each)
	w.campaign(1, each, bothChannels...)
	h, records := mock(t, nil)
	var mu sync.Mutex
	var seen int
	var refused time.Time
	d := open(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body := struct{ Channel string }{}
		raw := peek(r)
		refuse := false
		if json.Unmarshal(raw, &body) == nil && body.Channel == one {
			mu.Lock()
			if seen++; seen == 50 {
				refuse, refused = true, time.Now()
			}
			mu.Unlock()
		}
		if refuse {
			rw.Header().Set("Retry-After", "3")
			reply(429, `{"error":"too many requests"}`)(rw, r)
			return
		}
		h.ServeHTTP(rw, r)
	}))
	var senders []running
	for range 4 {
		senders = append(senders, start(t, w.workerPool(8), d.url, sending.Options{}))
	}
	at := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return refused
	}
	senders[0].until("the 429", func() bool { return !at().IsZero() })
	time.Sleep(time.Until(at().Add(wait + 200*time.Millisecond)))

	// What was already on its way has arrived 300 ms after the 429.
	during := map[string]int{}
	for channel, times := range posts(d) {
		for _, arrived := range times {
			if after := arrived.Sub(at()); after > 300*time.Millisecond && after < wait-50*time.Millisecond {
				during[channel]++
			}
		}
	}
	if during[one] != 0 {
		t.Errorf("%d SMS arrived while their channel waited", during[one])
	}
	if during["email"] < 100 {
		t.Errorf("%d emails arrived during the wait of SMS, want the channel to go on", during["email"])
	}
	senders[0].until("all sent", func() bool { return w.states() == "sent 600" })
	for _, r := range senders {
		r.stop()
	}
	limitHeld(t, d, records, 2*each)
}

// Row 5: the wait is in the database: a sender started during it keeps it.
func TestASenderStartedDuringAWaitKeepsIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 10)
	w.campaign(1, 10, bothChannels...)
	d := open(t, accepted)
	began := time.Now()
	if err := db.NewQueue(w.workerPool(2)).Block(context.Background(), one, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	r := w.send(d.url)
	r.until("all sent", func() bool { return w.states() == "sent 20" })
	at := posts(d)
	for _, arrived := range at[one] {
		if after := arrived.Sub(began); after < 2*time.Second {
			t.Fatalf("an SMS arrived %s into a wait of 2 s", after)
		}
	}
	for _, arrived := range at["email"] {
		if after := arrived.Sub(began); after >= 2*time.Second {
			t.Fatalf("an email waited %s with the SMS channel", after)
		}
	}
}

// Row 7: the provider stands still for a second and refuses what waited. It is
// sent within seconds, not at the end of its lease.
func TestWhatAStandingProviderRefusedIsSentWithinSeconds(t *testing.T) {
	t.Parallel()
	const each = 30
	w := newWorld(t, each)
	w.campaign(1, each, one)
	var mu sync.Mutex
	var until time.Time
	var refused int
	d := open(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if until.IsZero() {
			until = time.Now().Add(time.Second)
		}
		left := time.Until(until)
		if left > 0 {
			refused++
		}
		mu.Unlock()
		if left <= 0 {
			accepted(rw, r)
			return
		}
		time.Sleep(left)
		rw.Header().Set("Retry-After", "1")
		reply(429, `{"error":"too many requests"}`)(rw, r)
	}))
	w.send(d.url)
	for deadline := time.Now().Add(9 * time.Second); w.states() != "sent 30" && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if refused == 0 {
		t.Fatal("nothing was refused: it proves nothing")
	}
	if got := w.states(); got != "sent 30" {
		t.Errorf("9 s after %d refusals: %s, want sent 30", refused, got)
	}
}

// peek reads the body of a request and puts it back.
func peek(r *http.Request) []byte {
	raw, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return raw
}
