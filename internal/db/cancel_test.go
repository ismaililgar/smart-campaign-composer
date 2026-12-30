package db_test

// Ticket 24: once a cancel may have left, the message is not sent again.

import (
	"testing"
	"time"

	"campaign-composer/internal/db"
)

// Rows 4 and 6: a cancel without an answer may have reached the provider. With
// the permission back the message is cancelled again, not sent; any other cause
// closes it as always.
func TestAfterACancelWithoutAnAnswerNothingIsSent(t *testing.T) {
	t.Parallel()
	const ago = 5 * time.Minute
	lost := []past{{"unknown", ago}, {"no_answer", ago}}
	for name, c := range map[string]struct {
		earlier            []past
		withdrawn, stopped bool
		state              db.MessageState
	}{
		"permission there":          {earlier: lost, state: "skipped"},
		"the send was a crash":      {earlier: []past{{"", ago}, {"no_answer", ago}}, state: "skipped"},
		"a 429 after it":            {earlier: append(lost[:2:2], past{"rate_limited", ago}), state: "skipped"},
		"never sent after it":       {earlier: append(lost[:2:2], past{"not_sent", ago}), state: "skipped"},
		"two cancels":               {earlier: append(lost[:2:2], past{"no_answer", ago}), state: "skipped"},
		"no permission":             {earlier: lost, withdrawn: true, state: "skipped"},
		"stopped":                   {earlier: lost, stopped: true, state: "cancelled"},
		"refused before the cancel": {earlier: []past{{"unknown", ago}, {"refused", ago}, {"no_answer", ago}}, state: "failed"},
		"hour over":                 {earlier: []past{{"unknown", 61 * time.Minute}, {"no_answer", ago}}, state: "failed"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q, m := tried(t, c.earlier...)
			if c.withdrawn {
				exec(t, f.pool, "UPDATE people SET sms_permission = false")
			}
			if c.stopped {
				stopped(t, f.store, int64(queryInt(t, f.pool, "SELECT id FROM campaigns")))
			}
			d := decide(t, q, m)
			if d.Verdict != db.Ask || d.Final.State != c.state || d.Final.Reason == "" {
				t.Errorf("%q, cancelled makes it %q (%q); want ask, %q with a reason",
					d.Verdict, d.Final.State, d.Final.Reason, c.state)
			}
		})
	}
}
