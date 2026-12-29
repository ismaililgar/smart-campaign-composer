package db_test

// Row 21: an open message is "uncertain" as soon as an earlier request of it may
// have arrived, and its real state once there is a definite answer.

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// outcomes are those of the constraint attempts_outcome.
var outcomes = []string{"accepted", "refused", "rate_limited", "no_permission", "unknown",
	"unavailable", "not_sent", "found", "no_record", "no_answer"}

// lost is true for an outcome that leaves open whether the message arrived.
func lost(outcome string) bool { return outcome == "unknown" || outcome == "unavailable" }

// openCase is an open message: the outcomes of its attempts, "" for none. The
// last is the current one.
type openCase struct {
	attempts  []string
	over      bool // the lease of the current one has ended
	waiting   bool
	uncertain bool
}

func (c openCase) String() string {
	return fmt.Sprintf("%q, lease over %v, waiting %v", c.attempts, c.over, c.waiting)
}

func everyOpenCase() []openCase {
	cases := []openCase{
		{attempts: []string{""}},                              // on its way for the first time
		{attempts: []string{""}, over: true, uncertain: true}, // crash
		{attempts: []string{"", ""}, uncertain: true},         // crash, on its way again
		{attempts: []string{"rate_limited", ""}},              // a 429 does not count
		{attempts: []string{"not_sent", ""}},                  // nor an attempt given back
		{attempts: []string{"rate_limited", ""}, over: true, uncertain: true},
	}
	for _, o := range outcomes {
		cases = append(cases,
			openCase{attempts: []string{o}, waiting: true, uncertain: lost(o)},
			openCase{attempts: []string{"", o}, waiting: true, uncertain: true},
			// After a lost one: the next try or the cancel, answered or not.
			openCase{attempts: []string{"unknown", o}, waiting: true, uncertain: true},
			openCase{attempts: []string{"unavailable", o}, waiting: true, uncertain: true},
			openCase{attempts: []string{o, ""}, uncertain: lost(o)}) // on its way again
	}
	return cases
}

// open makes the message one that is being sent, with these attempts.
func open(t *testing.T, f fixture, message int64, c openCase) {
	t.Helper()
	lease := "50 seconds"
	if c.over {
		lease = "-1 second"
	}
	exec(t, f.pool, fmt.Sprintf(`UPDATE messages SET state = 'sending', attempt = %d, waiting = %v,
		next_at = clock_timestamp() + interval '%s' WHERE id = %d`, len(c.attempts), c.waiting, lease, message))
	for n, outcome := range c.attempts {
		exec(t, f.pool, fmt.Sprintf(`INSERT INTO attempts (message_id, number, leased_at, ended_at, outcome)
			VALUES (%d, %d, now(), CASE WHEN '%s' <> '' THEN now() END, nullif('%s', ''))`,
			message, n+1, outcome, outcome))
	}
}

func smsOf(t *testing.T, f fixture, campaign int64) (ids []int64) {
	t.Helper()
	var id int64
	forEachRow(t, f.pool, fmt.Sprintf("SELECT id FROM messages WHERE campaign_id = %d AND channel = 'sms' ORDER BY id", campaign),
		[]any{&id}, func() { ids = append(ids, id) })
	return ids
}

// sms is what the campaign and the totals say of the SMS, which have to agree.
func sms(t *testing.T, f fixture, campaign int64) (p db.Progress, total db.ChannelTotals) {
	t.Helper()
	c := readCampaign(t, f.store, campaign)
	totals, err := f.store.Totals(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	by := c.ByChannel.SMS
	if c.Progress.Sending != by.Sending+c.ByChannel.Email.Sending || c.Progress.Uncertain != by.Uncertain+c.ByChannel.Email.Uncertain {
		t.Errorf("progress %+v, by channel %+v", *c.Progress, *c.ByChannel)
	}
	return *c.Progress, totals[0]
}

func TestAnOpenMessageIsUncertainOnceARequestMayHaveArrived(t *testing.T) {
	t.Parallel()
	cases := everyOpenCase()
	f := newFixture(t, make([]customer, len(cases))...)
	id := izmirCampaign(t, f, "a brief")
	approveCampaign(t, f, id)
	messages := smsOf(t, f, id)
	sending, uncertain := 0, 0
	for i, c := range cases {
		open(t, f, messages[i], c)
		if c.uncertain {
			uncertain++
		} else {
			sending++
		}
		p, total := sms(t, f, id)
		got := []int{p.Sending, p.Uncertain, p.UncertainOpen, total.States["sending"], total.States["uncertain"]}
		if want := []int{sending, uncertain, uncertain, sending, uncertain}; !slices.Equal(got, want) {
			t.Errorf("%s: sending, uncertain, open; totals sending, uncertain = %v, want %v", c, got, want)
			sending, uncertain = p.Sending, p.Uncertain // judge the next case by itself
		}
	}
}

// Every final state takes over from "uncertain", and only then is it completed.
func TestAnUncertainMessageShowsItsRealStateOnceItIsFinal(t *testing.T) {
	t.Parallel()
	f := newFixture(t, make([]customer, 6)...)
	id := izmirCampaign(t, f, "a brief")
	approveCampaign(t, f, id)
	other := readyCampaign(t, f.store, "another brief", segment.Everyone()).ID
	produce(t, f.store, other, newTexts, "")
	approveCampaign(t, f, other)
	exec(t, f.pool, fmt.Sprintf("UPDATE messages SET state = 'sending' WHERE campaign_id = %d AND channel = 'email'", id))
	exec(t, f.pool, fmt.Sprintf("UPDATE messages SET state = 'sent' WHERE campaign_id = %d AND channel = 'email'", id))
	messages := smsOf(t, f, id)
	for _, m := range messages {
		open(t, f, m, openCase{attempts: []string{"unknown"}, waiting: true})
	}
	open(t, f, smsOf(t, f, other)[0], openCase{attempts: []string{""}})

	check := func(when string, want db.Progress, queue int) {
		t.Helper()
		p, total := sms(t, f, id)
		if p != want {
			t.Errorf("%s: %+v, want %+v", when, p, want)
		}
		if all := p.Queued + p.Sending + p.Sent + p.Failed + p.Skipped + p.Uncertain + p.Cancelled; all != 12 {
			t.Errorf("%s: the numbers add up to %d, want 12", when, all)
		}
		// The totals also have the other campaign: 6 SMS, one on its way.
		if total.Queue != queue+6 || total.States["sending"] != 1 {
			t.Errorf("%s: totals %+v", when, total)
		}
		listed, err := f.store.Campaigns(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range listed {
			if c.ID == id && (c.SendState == db.SendCompleted || c.SendState == db.SendStopped) != want.Completed {
				t.Errorf("%s: listed as %q", when, c.SendState)
			}
		}
	}
	check("all lost", db.Progress{Sent: 6, Uncertain: 6, UncertainOpen: 6}, 6)
	stop := stopped(t, f.store, id)
	if want := (db.Progress{Sent: 6, Uncertain: 6, UncertainOpen: 6, Stopped: true}); stop != want {
		t.Errorf("the stop says %+v, want %+v", stop, want)
	}
	for i, state := range []string{"sent", "failed", "skipped", "cancelled", "uncertain"} {
		exec(t, f.pool, fmt.Sprintf("UPDATE messages SET state = '%s' WHERE id = %d", state, messages[i]))
	}
	// One is uncertain for good, one still open.
	check("one open", db.Progress{Sent: 7, Failed: 1, Skipped: 1, Cancelled: 1, Uncertain: 2, UncertainOpen: 1, Stopped: true}, 1)
	exec(t, f.pool, fmt.Sprintf("UPDATE messages SET state = 'uncertain' WHERE id = %d", messages[5]))
	check("over", db.Progress{Sent: 7, Failed: 1, Skipped: 1, Cancelled: 1, Uncertain: 2, Completed: true, Stopped: true}, 0)

	if c := readCampaign(t, f.store, other); c.Progress.Sending != 1 || c.Progress.Queued != 11 || c.Progress.Uncertain != 0 {
		t.Errorf("the other campaign: %+v", *c.Progress)
	}
}

// The end of a lease is judged by the steady clock, not by that of the database.
func TestTheEndOfALeaseIsReadOffTheSteadyClock(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name      string
		steady    string // how far the steady clock is from the database
		lease     string // the end of the lease, from the time of the database
		uncertain int
	}{
		{"steady behind, over for the database only", "-1 hour", "-30 minutes", 0},
		{"steady behind, over for both", "-1 hour", "-2 hours", 1},
		{"steady ahead, over for the steady clock only", "1 hour", "30 minutes", 1},
		{"steady ahead, over for neither", "1 hour", "2 hours", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, make([]customer, 1)...)
			id := izmirCampaign(t, f, "a brief")
			approveCampaign(t, f, id)
			m := smsOf(t, f, id)[0]
			open(t, f, m, openCase{attempts: []string{""}})
			exec(t, f.pool, fmt.Sprintf("UPDATE messages SET next_at = clock_timestamp() + interval '%s' WHERE id = %d", c.lease, m))
			exec(t, f.pool, fmt.Sprintf("UPDATE steady_clock SET at = clock_timestamp() + interval '%s', seen_at = clock_timestamp()", c.steady))
			p, total := sms(t, f, id)
			got := []int{p.Uncertain, p.UncertainOpen, total.States["uncertain"], p.Sending}
			if want := []int{c.uncertain, c.uncertain, c.uncertain, 1 - c.uncertain}; !slices.Equal(got, want) {
				t.Errorf("uncertain, open, totals, sending = %v, want %v", got, want)
			}
		})
	}
}
