package sending_test

// A question that gets a 429 is no answer to it: the 70 minutes still end it.

import (
	"testing"
	"time"
)

// Row 13a and path 17: every question gets a 429. Its channel waits each time,
// the message is asked about again before 70 minutes and is uncertain after.
func TestAQuestionThatOnlyGets429Ends(t *testing.T) {
	t.Parallel()
	const waited = `SELECT coalesce(blocked_until >= blocked_at + interval '1 second', false)
		FROM send_slots WHERE channel = 'sms'`
	for name, c := range map[string]struct {
		ago   time.Duration
		ended bool
	}{
		"69 min": {69 * time.Minute, false},
		"71 min": {71 * time.Minute, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", unanswered(c.ago))
			d := open(t, asked(tooMany("1"), accepted))
			r := w.send(d.url)
			r.until("a question and its end", func() bool { return questions(d) > 0 && w.ended(1) > 0 })
			if got := w.text(waited); got != "true" {
				t.Errorf("the channel does not wait as told (%q)", got)
			}
			if c.ended {
				r.until("a final state", func() bool { return w.states() != "sending 1" })
				if got := w.states(); got != "uncertain 1" || w.text("SELECT reason <> '' FROM messages") != "true" {
					t.Errorf("%s, want uncertain 1 with a reason", got)
				}
			} else {
				r.until("asked again", func() bool { return questions(d) >= 2 })
				if got := w.states(); got != "sending 1" {
					t.Errorf("%s, want sending 1", got)
				}
			}
			if n := postCount(d); n != 0 {
				t.Errorf("%d messages posted, want 0", n)
			}
		})
	}
}
