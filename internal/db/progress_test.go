package db_test

// What the marketer is told about the sending.

import (
	"context"
	"fmt"
	"testing"

	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// move brings count queued messages of campaign id to state.
func move(t *testing.T, f fixture, id int64, state string, count int) {
	t.Helper()
	which := fmt.Sprintf(`id IN (SELECT id FROM messages WHERE campaign_id = %d AND state = 'queued'
		ORDER BY id LIMIT %d)`, id, count)
	var ids []int64
	var n int64
	forEachRow(t, f.pool, "SELECT id FROM messages WHERE "+which, []any{&n}, func() { ids = append(ids, n) })
	if len(ids) != count {
		t.Fatalf("%d queued messages, want %d", len(ids), count)
	}
	for _, one := range ids {
		exec(t, f.pool, fmt.Sprintf("UPDATE messages SET state = 'sending' WHERE id = %d", one))
		if state != "sending" {
			exec(t, f.pool, fmt.Sprintf("UPDATE messages SET state = '%s' WHERE id = %d", state, one))
		}
	}
}

func progress(t *testing.T, f fixture, id int64, want db.Progress) {
	t.Helper()
	c := readCampaign(t, f.store, id) // with the rights of the app
	if c.Progress == nil {
		t.Fatalf("no progress, want %+v", want)
	}
	if *c.Progress != want {
		t.Errorf("progress %+v, want %+v", *c.Progress, want)
	}
	p := c.Progress
	if all := p.Queued + p.Sending + p.Sent + p.Failed + p.Skipped + p.Uncertain; all != c.Receipt.SMS+c.Receipt.Email {
		t.Errorf("%d messages counted, the list has %d", all, c.Receipt.SMS+c.Receipt.Email)
	}
}

// Row 23: eight messages of the campaign, and eight of another one.
func TestProgressCountsTheMessagesOfTheCampaignByState(t *testing.T) {
	t.Parallel()
	f := newFixture(t, make([]customer, 4)...)
	id := izmirCampaign(t, f, "a brief")
	if c := readCampaign(t, f.store, id); c.Progress != nil {
		t.Errorf("not approved: progress %+v", *c.Progress)
	}
	approveCampaign(t, f, id)
	other := readyCampaign(t, f.store, "another brief", segment.Everyone()).ID
	produce(t, f.store, other, newTexts, "")
	approveCampaign(t, f, other)
	move(t, f, other, "sent", 3)

	progress(t, f, id, db.Progress{Queued: 8})
	move(t, f, id, "sending", 2)
	move(t, f, id, "sent", 2)
	progress(t, f, id, db.Progress{Queued: 4, Sending: 2, Sent: 2})
	move(t, f, id, "failed", 1)
	move(t, f, id, "skipped", 1)
	move(t, f, id, "uncertain", 2)
	progress(t, f, id, db.Progress{Sending: 2, Sent: 2, Failed: 1, Skipped: 1, Uncertain: 2})
	exec(t, f.pool, fmt.Sprintf(`UPDATE messages SET state = 'sent' WHERE id =
		(SELECT min(id) FROM messages WHERE campaign_id = %d AND state = 'sending')`, id))
	progress(t, f, id, db.Progress{Sending: 1, Sent: 3, Failed: 1, Skipped: 1, Uncertain: 2})
	exec(t, f.pool, fmt.Sprintf("UPDATE messages SET state = 'skipped' WHERE campaign_id = %d AND state = 'sending'", id))
	progress(t, f, id, db.Progress{Sent: 3, Failed: 1, Skipped: 2, Uncertain: 2, Completed: true})
	progress(t, f, other, db.Progress{Queued: 5, Sent: 3})
}

// Row 23: each final state alone completes a campaign; one message still queued
// does not.
func TestEveryFinalStateCompletesACampaign(t *testing.T) {
	t.Parallel()
	for state, want := range map[string]db.Progress{
		"sent":      {Sent: 2, Completed: true},
		"failed":    {Failed: 2, Completed: true},
		"skipped":   {Skipped: 2, Completed: true},
		"uncertain": {Uncertain: 2, Completed: true},
	} {
		t.Run(state, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, customer{})
			id := izmirCampaign(t, f, "a brief")
			approveCampaign(t, f, id)
			move(t, f, id, state, 1)
			almost := want
			almost.Queued, almost.Completed = 1, false
			almost.Sent, almost.Failed, almost.Skipped, almost.Uncertain =
				almost.Sent/2, almost.Failed/2, almost.Skipped/2, almost.Uncertain/2
			progress(t, f, id, almost)
			move(t, f, id, state, 1)
			progress(t, f, id, want)
			if c, err := f.store.Campaigns(context.Background()); err != nil || len(c) != 1 {
				t.Errorf("the list: %v", err)
			}
		})
	}
}
