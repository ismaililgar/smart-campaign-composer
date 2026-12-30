package sending_test

// A wait that is very long, that cannot be written at once, or that begins while
// messages are held.

import (
	"io"
	"net/http"
	"testing"
	"time"
)

// tooMany answers 429 with that Retry-After.
func tooMany(after string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", after)
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, `{"error":"too many requests"}`)
	}
}

// Row 4a and path 20: a number too large for its type is a long wait, never a
// short one. The longest at once is 1 hour.
func TestARetryAfterTooLargeIsALongWait(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		after  string
		noDate bool
	}{
		"10 digits":                  {after: "9999999999"},
		"20 digits":                  {after: "99999999999999999999"},
		"30 digits":                  {after: "999999999999999999999999999999"},
		"the year 9999":              {after: "Fri, 31 Dec 9999 23:59:59 GMT"},
		"the year 9999 without Date": {after: "Fri, 31 Dec 9999 23:59:59 GMT", noDate: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			d := open(t, first(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				if c.noDate {
					rw.Header()["Date"] = nil
				}
				tooMany(c.after)(rw, r)
			}), accepted))
			r := w.send(d.url)
			r.until("an outcome", w.answered)
			time.Sleep(1500 * time.Millisecond)
			if got := w.text(`SELECT blocked_until - steady_now()
				BETWEEN interval '59 minutes 50 seconds' AND interval '1 hour'
				FROM send_slots WHERE channel = 'sms'`); got != "true" {
				t.Errorf("the channel does not wait for 1 hour (%q)", got)
			}
			if n := d.count(); n != 1 {
				t.Errorf("%d requests, want 1", n)
			}
		})
	}
}

// Row 5a and path 19: the wait of the channel is written first. While it cannot
// be written the message stays held, and a worker that is gone right after it
// has left the channel waiting.
func TestTheWaitIsWrittenBeforeTheResult(t *testing.T) {
	t.Parallel()
	const waits = `SELECT coalesce(blocked_until > clock_timestamp() + interval '20 seconds', false)
		FROM send_slots WHERE channel = 'sms'`
	for name, c := range map[string]struct {
		refused, granted string
		waitsMeanwhile   string
	}{
		"the wait cannot be written": {"REVOKE UPDATE (blocked_at, blocked_until) ON send_slots FROM campaign_worker",
			"GRANT UPDATE (blocked_at, blocked_until) ON send_slots TO campaign_worker", "false"},
		"the result cannot be written": {"REVOKE UPDATE (outcome) ON attempts FROM campaign_worker",
			"GRANT UPDATE (outcome) ON attempts TO campaign_worker", "true"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.exec(c.refused)
			d := open(t, first(tooMany("30"), accepted))
			r := w.send(d.url)
			r.until("the request", func() bool { return d.count() == 1 })
			time.Sleep(1500 * time.Millisecond)
			if got := w.text(waits); got != c.waitsMeanwhile {
				t.Errorf("meanwhile the channel waits: %s, want %s", got, c.waitsMeanwhile)
			}
			if got := w.outcomes(); got != "-" {
				t.Errorf("meanwhile the message has the result %q, want none", got)
			}
			w.exec(c.granted)
			r.until("the result", w.answered)
			if got := w.text(waits); got != "true" {
				t.Error("the channel does not wait")
			}
			if got := w.outcomes(); got != "rate_limited" || d.count() != 1 {
				t.Errorf("outcome %q, %d requests; want rate_limited, 1", got, d.count())
			}
		})
	}
}

// Row 5b and path 21: what is held when its channel is told to wait goes back
// unsent, nothing more is taken, and it does not look as if it may have arrived.
func TestAChannelThatWaitsGivesBackWhatIsHeld(t *testing.T) {
	t.Parallel()
	for name, wait := range map[string]string{"3 seconds": "3 seconds", "longer than a lease": "1 hour"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 30)
			w.campaign(1, 30, bothChannels...)
			held := w.holdSlots()
			d := open(t, noRecord(accepted))
			r := w.send(d.url)
			const smsAttempts = `SELECT count(*) FROM attempts a JOIN messages m ON m.id = a.message_id
				WHERE m.channel = 'sms'`
			r.until("10 SMS held", func() bool { return w.text(smsAttempts) == "10" })
			began := time.Now()
			if _, err := held.Exec(t.Context(), `UPDATE send_slots SET blocked_at = clock_timestamp(),
				blocked_until = clock_timestamp() + $1::text::interval WHERE channel = 'sms'`, wait); err != nil {
				t.Fatal(err)
			}
			if err := held.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}
			time.Sleep(1500 * time.Millisecond)

			if n := len(posts(d)[one]); n != 0 {
				t.Errorf("%d SMS arrived while their channel waits", n)
			}
			if n := len(posts(d)["email"]); n != 30 {
				t.Errorf("%d emails arrived meanwhile, want 30", n)
			}
			if got := w.text(smsAttempts); got != "10" {
				t.Errorf("%s attempts of SMS, want only the 10 taken before the wait", got)
			}
			if got := w.text(smsAttempts + ` AND a.outcome = 'not_sent' AND a.sent_at IS NULL
				AND (m.next_at IS NULL OR m.next_at <= clock_timestamp())`); got != "10" {
				t.Errorf("%s of the 10 held went back as not_sent, due at once", got)
			}

			if wait == "1 hour" { // as if two hours had passed
				w.exec("UPDATE attempts SET leased_at = leased_at - interval '2 hours' WHERE outcome = 'not_sent'")
				w.exec("UPDATE send_slots SET blocked_at = NULL, blocked_until = NULL")
			}
			r.until("all sent", func() bool { return w.states() == "sent 60" })
			if after := time.Since(began); wait == "3 seconds" && after < 3*time.Second {
				t.Errorf("all sent %s into a wait of 3 s", after)
			}
			if n, q := postCount(d), questions(d); n != 60 || q != 0 {
				t.Errorf("%d messages and %d questions, want 60 and 0", n, q)
			}
		})
	}
}

// questions is how often the provider was told to cancel a key.
func questions(d *door) (n int) {
	for _, a := range d.arrivals() {
		if isCancel(a.path) {
			n++
		}
	}
	return n
}
