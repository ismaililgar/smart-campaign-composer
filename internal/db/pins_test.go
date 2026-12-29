package db_test

// Rules of the retry that another layer tests too, or that a change of the wait
// had left without a test.

import (
	"testing"
	"time"

	"campaign-composer/internal/db"
)

// An attempt has one result, also while its message waits for the next try.
func TestAWaitingMessageTakesNoSecondResult(t *testing.T) {
	t.Parallel()
	f, q := queued(t, 1)
	m := takeOne(t, q)
	first := db.Result{Outcome: "unknown", SentAgo: time.Millisecond, Wait: time.Minute}
	if !finish(t, q, m, first) {
		t.Fatal("the first result was not taken")
	}
	before := record(t, f.pool, m.ID)
	if finish(t, q, m, db.Result{State: "failed", Outcome: "refused", Reason: "late", SentAgo: time.Millisecond}) {
		t.Error("a second result was taken")
	}
	if after := record(t, f.pool, m.ID); after != before {
		t.Errorf("the message changed:\n%s\n%s", before, after)
	}
}

// Row 8 and path 16: what never left does not begin the hour.
func TestTheHourDoesNotBeginWithWhatWasNotSent(t *testing.T) {
	t.Parallel()
	_, q, m := tried(t, past{"not_sent", 61 * time.Minute}, past{"no_permission", 61 * time.Minute})
	if d := decide(t, q, m); d.Verdict != db.MaySend || !between(d.SendLeft, 59*time.Minute, time.Hour) {
		t.Errorf("%q with %s left to send, want may_send with an hour", d.Verdict, d.SendLeft)
	}
}

// Row 14: a crashed worker can have sent until 49 s after its lease began, so
// it is asked about from 59 s on and "no record" counts after 109 s.
func TestAfterACrashTheTimesCountFromTheLatestSend(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		ago, later, certain time.Duration
	}{
		"50 s":  {ago: 50 * s, later: 9 * s},
		"100 s": {ago: 100 * s, certain: 9 * s},
		"111 s": {ago: 111 * s},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q, m := tried(t, past{"", c.ago})
			exec(t, f.pool, "UPDATE people SET sms_permission = false")
			d := decide(t, q, m)
			switch {
			case c.later > 0:
				if d.Verdict != db.AskLater || !between(d.Wait, c.later-600*time.Millisecond, c.later+50*time.Millisecond) {
					t.Errorf("%q in %s, want ask_later in %s", d.Verdict, d.Wait, c.later)
				}
			case c.certain > 0:
				if d.Verdict != db.Ask || d.Final.State != "" || !between(d.CertainIn, c.certain-700*time.Millisecond, c.certain+50*time.Millisecond) {
					t.Errorf("%q, no record closes it as %q, counts in %s; want ask, not yet, in %s", d.Verdict, d.Final.State, d.CertainIn, c.certain)
				}
			case d.Verdict != db.Ask || d.Final.State != "skipped":
				t.Errorf("%q, no record closes it as %q; want ask, skipped", d.Verdict, d.Final.State)
			}
		})
	}
}

// Row 17: a completed campaign was not stopped.
func TestACompletedCampaignIsNotStopped(t *testing.T) {
	t.Parallel()
	f, q := queued(t, 1)
	for _, channel := range []string{"sms", "email"} {
		m := take(t, q, channel, 1)[0]
		if !finish(t, q, m, db.Result{State: "sent", Outcome: "accepted", SentAgo: time.Millisecond}) {
			t.Fatal("not finished")
		}
	}
	p := stopped(t, f.store, int64(queryInt(t, f.pool, "SELECT id FROM campaigns")))
	if want := (db.Progress{Sent: 2, Completed: true}); p != want {
		t.Errorf("stop says %+v, want %+v", p, want)
	}
	if n := queryInt(t, f.pool, "SELECT count(*) FROM campaign_stops"); n != 0 {
		t.Errorf("%d stops stored, want 0", n)
	}
}
