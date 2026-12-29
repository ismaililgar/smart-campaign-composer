package db_test

// A send that failed for the moment just as its campaign was stopped.

import (
	"testing"
	"time"

	"campaign-composer/internal/db"
)

// Row 19a: its wait was meant for the next send, and there is none. So it is
// due at once, also if the stop could not see it yet. The wait before a
// question stays, and so does that of another campaign.
func TestAFailedSendOfAStoppedCampaignIsDueAtOnce(t *testing.T) {
	t.Parallel()
	const wait = 4 * time.Minute
	unavailable := db.Result{Outcome: "unavailable", SentAgo: time.Millisecond, Wait: wait}
	unknown := db.Result{Outcome: "unknown", SentAgo: time.Millisecond, Wait: wait}
	for name, c := range map[string]struct {
		earlier []past
		result  db.Result
		during  bool // the stop comes while the result is committing
		running bool // the campaign is not stopped
		due     bool
	}{
		"503 after the stop":           {result: unavailable, due: true},
		"no answer after the stop":     {result: unknown, due: true},
		"503 during the stop":          {result: unavailable, during: true, due: true},
		"no answer during the stop":    {result: unknown, during: true, due: true},
		"503, not stopped":             {result: unavailable, running: true},
		"a question without an answer": {[]past{{"unknown", 5 * time.Minute}}, db.Result{Outcome: "no_answer", Wait: wait}, false, false, false},
		"no record, not certain yet":   {[]past{{"unknown", 30 * time.Second}}, db.Result{Outcome: "no_record", Wait: wait}, false, false, false},
		"to be asked about later":      {[]past{{"unknown", time.Second}}, db.Result{Outcome: "not_sent", Wait: wait}, false, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q, m := tried(t, c.earlier...)
			id := int64(queryInt(t, f.pool, "SELECT id FROM campaigns"))
			ends := func() { finish(t, q, m, c.result) }
			switch {
			case c.running:
				ends()
			case c.during:
				release := holdCommit(t, f.pool, "UPDATE ON attempts")
				first := beside(t, f.pool, 1, ends)
				second := beside(t, f.pool, 2, func() { stopped(t, f.store, id) })
				release()
				<-first
				<-second
			default:
				stopped(t, f.store, id)
				ends()
			}
			got := take(t, q, "sms", 10)
			if c.due && (len(got) != 1 || got[0].ID != m.ID) {
				t.Errorf("took %d messages, want the one that failed", len(got))
			}
			if !c.due && len(got) != 0 {
				t.Errorf("took %d messages, want none before the wait is over", len(got))
			}
		})
	}
}
