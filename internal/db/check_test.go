package db_test

// The one read before a request leaves: lease and permission.

import (
	"context"
	"fmt"
	"testing"
	"time"

	"campaign-composer/internal/db"
)

func check(t *testing.T, q *db.Queue, m db.Leased, want db.Verdict, when string) {
	t.Helper()
	got, err := q.Check(context.Background(), m)
	if err != nil {
		t.Fatalf("%s: check: %v", when, err)
	}
	if got.Verdict != want {
		t.Errorf("%s: %q, want %q", when, got.Verdict, want)
	}
}

// Row 13: a request of 10 s needs a lease of 11 s. The clock stands still.
func TestCheckWantsElevenSecondsOfTheOwnLease(t *testing.T) {
	t.Parallel()
	f, _ := queued(t, 1)
	q := clockedQueue(t, f.pool, "at")
	m := takeOne(t, q)
	check(t, q, m, db.MaySend, "just taken")
	for left, want := range map[string]db.Verdict{
		"11 seconds": db.MaySend, "10.999999 seconds": db.LeaseOver, "0 seconds": db.LeaseOver, "-1 hour": db.LeaseOver,
	} {
		exec(t, f.pool, "UPDATE messages SET next_at = (SELECT at FROM moved.clock) + interval '"+left+"' WHERE state = 'sending'")
		before := record(t, f.pool, m.ID)
		check(t, q, m, want, left+" left")
		if record(t, f.pool, m.ID) != before {
			t.Errorf("%s left: the check changed the message", left)
		}
	}
}

// Row 13: the message is no longer this worker's.
func TestCheckRefusesAnAttemptThatIsNotTheCurrentOne(t *testing.T) {
	t.Parallel()
	f, q := queued(t, 1)
	first := takeOne(t, q)
	leaseEnds(t, f.pool, first.ID, "-1 millisecond")
	second := takeOne(t, q)
	check(t, q, first, db.LeaseOver, "taken by another")
	check(t, q, second, db.MaySend, "the holder")
	exec(t, f.pool, "UPDATE people SET sms_permission = false")
	check(t, q, first, db.LeaseOver, "taken by another, no permission")
	exec(t, f.pool, "UPDATE people SET sms_permission = true")
	if !finish(t, q, second, db.Result{State: "sent", Outcome: "accepted"}) {
		t.Fatal("not written")
	}
	check(t, q, second, db.LeaseOver, "final, with the lease still ahead")
}

// Row 16: the permission of this channel, as it is now.
func TestCheckReadsThePermissionOfTheChannelNow(t *testing.T) {
	t.Parallel()
	for channel, other := range map[string]string{"sms": "email", "email": "sms"} {
		t.Run(channel, func(t *testing.T) {
			t.Parallel()
			f, q := queued(t, 1)
			got := take(t, q, channel, 1)
			if len(got) != 1 {
				t.Fatalf("took %d", len(got))
			}
			set := func(of string, permitted bool) {
				exec(t, f.pool, fmt.Sprintf("UPDATE people SET %s_permission = %t", of, permitted))
			}
			check(t, q, got[0], db.MaySend, "permitted")
			set(channel, false)
			check(t, q, got[0], db.NotPermitted, "withdrawn, first attempt")
			set(channel, true)
			set(other, false)
			check(t, q, got[0], db.MaySend, "given back, the other channel withdrawn")
		})
	}
}

// Row 17: whether an earlier attempt may have arrived. "" is one without an
// outcome. If one may have, the provider is asked: not before 10 s after the
// last request left. After a refusal it is asked also with permission.
func TestCheckIsUnsureWhenAnEarlierAttemptMayHaveArrived(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		earlier []string
		want    db.Verdict
	}{
		"no outcome":               {[]string{""}, db.Ask},
		"accepted":                 {[]string{"accepted"}, db.Ask},
		"refused":                  {[]string{"refused"}, db.Ask},
		"unknown":                  {[]string{"unknown"}, db.Ask},
		"rate limited":             {[]string{"rate_limited"}, db.NotPermitted},
		"no permission":            {[]string{"no_permission"}, db.NotPermitted},
		"only the first may have":  {[]string{"unknown", "rate_limited", "no_permission"}, db.Ask},
		"only the second may have": {[]string{"rate_limited", "", "rate_limited"}, db.Ask},
		"none of several may have": {[]string{"rate_limited", "rate_limited", "no_permission"}, db.NotPermitted},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// A second message has an attempt that may have arrived: it is not of
			// this one.
			f, q := queued(t, 2)
			all := take(t, q, "sms", 2)
			if len(all) != 2 {
				t.Fatalf("took %d", len(all))
			}
			m := all[0]
			for i, outcome := range c.earlier {
				// Its request left now; of one without an outcome no time is known.
				exec(t, f.pool, fmt.Sprintf(`UPDATE attempts SET outcome = nullif('%[1]s', ''),
					sent_at = CASE WHEN '%[1]s' NOT IN ('', 'no_permission') THEN leased_at END,
					ended_at = CASE WHEN '%[1]s' <> '' THEN leased_at END
					WHERE message_id = %[2]d AND number = %[3]d`, outcome, m.ID, i+1))
				leaseEnds(t, f.pool, m.ID, "-1 millisecond")
				m = takeOne(t, q)
				if m.ID != all[0].ID || m.Attempt != i+2 {
					t.Fatalf("took %+v", m)
				}
			}
			later := func() {
				exec(t, f.pool, fmt.Sprintf(`UPDATE attempts SET leased_at = leased_at - interval '2 minutes',
					sent_at = sent_at - interval '2 minutes', ended_at = ended_at - interval '2 minutes'
					WHERE message_id = %d AND number < %d`, m.ID, m.Attempt))
			}
			if name == "refused" {
				check(t, q, m, db.AskLater, "with permission, just after the request")
				later()
				check(t, q, m, db.Ask, "with permission")
				exec(t, f.pool, "UPDATE people SET sms_permission = false")
				check(t, q, m, db.Ask, "without permission")
				return
			}
			check(t, q, m, db.MaySend, "with permission")
			exec(t, f.pool, "UPDATE people SET sms_permission = false")
			if c.want == db.Ask {
				check(t, q, m, db.AskLater, "without permission, just after the request")
				later()
			}
			check(t, q, m, c.want, "without permission")
		})
	}
}

// Row 13: a check that could not read does not say yes.
func TestCheckThatCannotReadSaysSo(t *testing.T) {
	t.Parallel()
	_, q := queued(t, 1)
	m := takeOne(t, q)
	ctx, cancel := context.WithTimeout(context.Background(), -time.Second)
	defer cancel()
	if got, err := q.Check(ctx, m); err == nil || got.Verdict == db.MaySend {
		t.Errorf("verdict %q, error %v", got.Verdict, err)
	}
}
