package sending_test

// How long a channel waits, and a stop while it does.

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Row 11: at most 1 hour at once, then the channel is tried again.
func TestARetryAfterIsAtMostAnHour(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		after, want time.Duration
		date        bool
	}{
		"59 min":         {59 * time.Minute, 59 * time.Minute, false},
		"1 h":            {time.Hour, time.Hour, false},
		"3 h":            {3 * time.Hour, time.Hour, false},
		"59 min as date": {59 * time.Minute, 59 * time.Minute, true},
		"1 h as date":    {time.Hour, time.Hour, true},
		"3 h as date":    {3 * time.Hour, time.Hour, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			d := open(t, first(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				after := strconv.Itoa(int(c.after.Seconds()))
				if c.date {
					after = time.Now().Add(c.after).UTC().Format(http.TimeFormat)
				}
				tooMany(after)(rw, r)
			}), accepted))
			r := w.send(d.url)
			r.until("an outcome", w.answered)
			want := int(c.want.Seconds())
			if got := w.text(`SELECT extract(epoch FROM blocked_until - steady_now()) BETWEEN $1 - 5 AND $1 + 1
				FROM send_slots WHERE channel = 'sms'`, want); got != "true" {
				t.Fatalf("the channel does not wait %s", c.want)
			}
			// As if the wait had passed but for a second.
			w.exec(`UPDATE send_slots SET blocked_at = blocked_at - ($1::int - 1) * interval '1 second',
				blocked_until = blocked_until - ($1::int - 1) * interval '1 second' WHERE channel = 'sms'`, want)
			r.until("sent", func() bool { return w.states() == "sent 1" })
			if n := d.count(); n != 2 {
				t.Errorf("%d requests, want 2", n)
			}
		})
	}
}

// Row 12 and path 10: what cannot have arrived is cancelled while the channel
// still waits.
func TestAStopWhileTheChannelWaitsCancelsWhatCannotHaveArrived(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 40)
	w.campaign(1, 30, one)
	w.campaign(31, 40, one)
	w.history("person_id = 30", unanswered(5*time.Minute))
	w.exec("UPDATE messages SET waiting = true, next_at = clock_timestamp() + interval '1 hour' WHERE person_id = 30")
	d := open(t, noRecord(tooMany("3600")))
	r := w.send(d.url)
	r.until("the channel waits", func() bool {
		return w.text("SELECT blocked_until IS NOT NULL FROM send_slots WHERE channel = 'sms'") == "true"
	})
	time.Sleep(time.Second)
	requests := d.count()
	const spacing = "SELECT next_at FROM send_slots WHERE channel = 'sms'"
	slotBefore := w.text(spacing)

	began := time.Now()
	w.stop(1)
	const open1 = "SELECT count(*) FROM messages WHERE campaign_id = 1 AND state IN ('queued', 'sending') AND person_id <> 30"
	r.until("all that cannot have arrived is final", func() bool { return w.text(open1) == "0" })
	if after := time.Since(began); after > 10*time.Second {
		t.Errorf("cancelled %s after the stop", after)
	}
	time.Sleep(time.Second)
	if got := w.statesOf(1); got != "cancelled 29, sending 1" {
		t.Errorf("stopped campaign: %s, want cancelled 29, sending 1", got)
	}
	if got := w.statesOf(2); got != "queued 10" {
		t.Errorf("the other campaign: %s, want queued 10", got)
	}
	if n := d.count(); n != requests {
		t.Errorf("%d requests after the stop", n-requests)
	}
	for _, a := range d.arrivals() {
		if strings.Contains(a.Key+a.path, ":30:") {
			t.Errorf("the message that may have arrived is asked about during the wait: %s %s", a.method, a.path)
		}
	}
	if got := w.text(spacing); got != slotBefore {
		t.Error("a slot was taken for a cancelled message")
	}
}
