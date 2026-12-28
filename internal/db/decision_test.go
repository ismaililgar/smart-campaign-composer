package db_test

// What the check finds for a message with earlier attempts: when the provider
// is asked, when "no record" counts and when the hour is over.

import (
	"context"
	"testing"
	"time"

	"campaign-composer/internal/db"
)

// past is an earlier attempt that long ago; a negative time is in the future,
// as of a clock that was set back. "" is one of a worker that crashed.
type past struct {
	outcome string
	ago     time.Duration
}

// tried is an SMS whose earlier attempts ended so; the current one was just
// taken.
func tried(t *testing.T, earlier ...past) (fixture, *db.Queue, db.Leased) {
	t.Helper()
	f, q := queued(t, 1)
	m := takeOne(t, q)
	for _, a := range earlier {
		_, err := f.pool.Exec(context.Background(), `UPDATE attempts SET leased_at = now() - $1::interval, outcome = nullif($2, ''),
			sent_at = CASE WHEN $2 NOT IN ('', 'not_sent', 'no_permission') THEN now() - $1::interval END,
			ended_at = CASE WHEN $2 <> '' THEN now() - $1::interval END
			WHERE message_id = $3 AND number = $4`, a.ago, a.outcome, m.ID, m.Attempt)
		if err != nil {
			t.Fatal(err)
		}
		leaseEnds(t, f.pool, m.ID, "-1 millisecond")
		m = takeOne(t, q)
	}
	return f, q, m
}

func decide(t *testing.T, q *db.Queue, m db.Leased) db.Decision {
	t.Helper()
	d, err := q.Check(context.Background(), m)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	return d
}

func between(d, low, high time.Duration) bool { return d >= low && d <= high }

const s = time.Second

// Row 14: not asked before 10 s after the last request; "no record" counts 10 s
// after a 5xx and 60 s after a request without an answer.
func TestWhenTheProviderIsAskedAndWhenNoRecordCounts(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		earlier []past
		later   time.Duration // > 0: asked this much later, not now
		certain time.Duration // > 0: "no record" counts only this much later
	}{
		"9 s after a 503":            {earlier: []past{{"unavailable", 9 * s}}, later: s},
		"11 s after a 503":           {earlier: []past{{"unavailable", 11 * s}}},
		"9 s after no answer":        {earlier: []past{{"unknown", 9 * s}}, later: s},
		"11 s after no answer":       {earlier: []past{{"unknown", 11 * s}}, certain: 49 * s},
		"59 s after no answer":       {earlier: []past{{"unknown", 59 * s}}, certain: s},
		"61 s after no answer":       {earlier: []past{{"unknown", 61 * s}}},
		"59 s after a crash":         {earlier: []past{{"", 59 * s}}, certain: -1},
		"130 s after a crash":        {earlier: []past{{"", 130 * s}}},
		"a 503 after no answer":      {earlier: []past{{"unknown", 30 * s}, {"unavailable", 11 * s}}, certain: 30 * s},
		"no answer after a 503":      {earlier: []past{{"unavailable", 30 * s}, {"unknown", 11 * s}}, certain: 49 * s},
		"9 s after the second of 2":  {earlier: []past{{"unknown", 90 * s}, {"unavailable", 9 * s}}, later: s},
		"2 minutes after no answers": {earlier: []past{{"unknown", 130 * s}, {"unknown", 120 * s}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q, m := tried(t, c.earlier...)
			exec(t, f.pool, "UPDATE people SET sms_permission = false")
			d := decide(t, q, m)
			if c.later > 0 {
				if d.Verdict != db.AskLater || !between(d.Wait, c.later-600*time.Millisecond, c.later+50*time.Millisecond) {
					t.Errorf("%q in %s, want ask_later in %s", d.Verdict, d.Wait, c.later)
				}
				return
			}
			if d.Verdict != db.Ask || !d.MayHaveArrived {
				t.Fatalf("%q, may have arrived %t; want ask, true", d.Verdict, d.MayHaveArrived)
			}
			switch {
			case c.certain == 0:
				if d.Final.State != "skipped" {
					t.Errorf("with no record it becomes %q in %s, want skipped now", d.Final.State, d.CertainIn)
				}
			case d.Final.State != "":
				t.Errorf("no record closes it as %q already", d.Final.State)
			case c.certain > 0 && !between(d.CertainIn, c.certain-700*time.Millisecond, c.certain+50*time.Millisecond):
				t.Errorf("no record counts in %s, want %s", d.CertainIn, c.certain)
			}
		})
	}
}

// Row 14 and path 14: the clock of the database was set back by an hour. The
// question does not wait for the hour and does not close too early.
func TestAQuestionWhenTheClockOfTheDatabaseWasSetBack(t *testing.T) {
	t.Parallel()
	for name, outcome := range map[string]string{"no answer": "unknown", "503": "unavailable"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q, m := tried(t, past{outcome, -time.Hour})
			exec(t, f.pool, "UPDATE people SET sms_permission = false")
			switch d := decide(t, q, m); d.Verdict {
			case db.AskLater:
				if !between(d.Wait, time.Millisecond, 10500*time.Millisecond) {
					t.Errorf("asked in %s, want within 10 s", d.Wait)
				}
			case db.Ask:
				if d.Final.State != "" || !between(d.CertainIn, time.Millisecond, 60500*time.Millisecond) {
					t.Errorf("no record makes it %q, in %s; want not yet, within 60 s", d.Final.State, d.CertainIn)
				}
			default:
				t.Errorf("%q, want a question", d.Verdict)
			}
		})
	}
}

// Rows 8, 9 and 12: what closes a message that may have arrived if the provider
// has no record, and how long is left.
func TestWhatNoRecordMakesOfAMessage(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		earlier   []past
		withdrawn bool
		state     db.MessageState
	}{
		"no permission":              {[]past{{"unknown", 5 * time.Minute}}, true, "skipped"},
		"no permission, hour over":   {[]past{{"unknown", 61 * time.Minute}}, true, "skipped"},
		"hour over":                  {[]past{{"unknown", 61 * time.Minute}}, false, "failed"},
		"refused":                    {[]past{{"unknown", 5 * time.Minute}, {"refused", 2 * time.Minute}}, false, "failed"},
		"refused, then no permitted": {[]past{{"unknown", 5 * time.Minute}, {"refused", 2 * time.Minute}}, true, "skipped"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, q, m := tried(t, c.earlier...)
			if c.withdrawn {
				exec(t, f.pool, "UPDATE people SET sms_permission = false")
			}
			d := decide(t, q, m)
			if d.Verdict != db.Ask || d.Final.State != c.state {
				t.Errorf("%q, with no record %q; want ask, %q", d.Verdict, d.Final.State, c.state)
			}
		})
	}
	t.Run("hour over, nothing can have arrived", func(t *testing.T) {
		t.Parallel()
		_, q, m := tried(t, past{"rate_limited", 61 * time.Minute})
		if d := decide(t, q, m); d.Verdict != db.Close || d.Final.State != "failed" || d.Final.Reason == "" {
			t.Errorf("%q, %q, reason %q; want close, failed", d.Verdict, d.Final.State, d.Final.Reason)
		}
	})
}

// Rows 8 and 13: what is left of the hour and of the 70 minutes, and which
// attempts and questions have no result.
func TestTheDecisionCountsTheTimeAndTheTries(t *testing.T) {
	t.Parallel()
	_, q, m := tried(t, past{"unknown", 59 * time.Minute}, past{"unavailable", 30 * time.Minute},
		past{"", 20 * time.Minute}, past{"rate_limited", 10 * time.Minute}, past{"not_sent", 5 * time.Minute},
		past{"no_answer", 2 * time.Minute})
	d := decide(t, q, m)
	if !between(d.SendLeft, 50*s, 61*s) || !between(d.AskLeft, 10*time.Minute+50*s, 11*time.Minute+s) {
		t.Errorf("%s left to send and %s to ask, want about 1 min and 11 min", d.SendLeft, d.AskLeft)
	}
	if !d.MayHaveArrived || d.Tries != 3 || d.Questions != 1 {
		t.Errorf("may have arrived %t, %d tries, %d questions; want true, 3, 1", d.MayHaveArrived, d.Tries, d.Questions)
	}
}
