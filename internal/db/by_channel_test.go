package db_test

// What the marketer is told about each channel.

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// inStates brings the messages of campaign id on channel, the first queued
// first, to states.
func inStates(t *testing.T, f fixture, id int64, channel string, states []string) {
	t.Helper()
	var ids []int64
	var n int64
	forEachRow(t, f.pool, fmt.Sprintf("SELECT id FROM messages WHERE campaign_id = %d AND channel = '%s' ORDER BY id", id, channel),
		[]any{&n}, func() { ids = append(ids, n) })
	if len(ids) != len(states) {
		t.Fatalf("%d %s messages, want %d", len(ids), channel, len(states))
	}
	for i, state := range states {
		if state != "queued" && state != "cancelled" {
			exec(t, f.pool, fmt.Sprintf("UPDATE messages SET state = 'sending' WHERE id = %d", ids[i]))
		}
		exec(t, f.pool, fmt.Sprintf("UPDATE messages SET state = '%s' WHERE id = %d", state, ids[i]))
	}
}

// Row 2: every state has another number on each channel, and a second campaign
// has messages too.
func TestEveryStateIsCountedForItsChannel(t *testing.T) {
	t.Parallel()
	f := newFixture(t, make([]customer, 28)...)
	id := izmirCampaign(t, f, "a brief")
	if c := readCampaign(t, f.store, id); c.ByChannel != nil {
		t.Errorf("not approved: %+v", *c.ByChannel)
	}
	approveCampaign(t, f, id)
	other := readyCampaign(t, f.store, "another brief", segment.Everyone()).ID
	produce(t, f.store, other, newTexts, "")
	approveCampaign(t, f, other)

	all := []string{"queued", "sending", "sent", "failed", "skipped", "uncertain", "cancelled"}
	var sms, email []string
	for i, state := range all {
		for range i + 1 {
			sms = append(sms, state)
		}
		for range 7 - i {
			email = append(email, state)
		}
	}
	inStates(t, f, id, "sms", sms)
	inStates(t, f, id, "email", email)

	c := readCampaign(t, f.store, id)
	want := &db.ByChannel{
		SMS:   db.ChannelProgress{Queued: 1, Sending: 2, Sent: 3, Failed: 4, Skipped: 5, Uncertain: 6, Cancelled: 7},
		Email: db.ChannelProgress{Queued: 7, Sending: 6, Sent: 5, Failed: 4, Skipped: 3, Uncertain: 2, Cancelled: 1},
	}
	if !reflect.DeepEqual(c.ByChannel, want) {
		t.Fatalf("by channel %+v, want %+v", c.ByChannel, want)
	}
	if c.Receipt.SMS != 28 || c.Receipt.Email != 28 {
		t.Errorf("receipt %+v, want the 28 and 28 that were counted", c.Receipt)
	}
}

// Row 3: the messages accepted in the last 5 s, of this campaign only.
func TestTheSpeedIsWhatWasAcceptedInTheLastFiveSeconds(t *testing.T) {
	t.Parallel()
	f := newFixture(t, make([]customer, 10)...)
	id := izmirCampaign(t, f, "a brief")
	approveCampaign(t, f, id)
	other := readyCampaign(t, f.store, "another brief", segment.Everyone()).ID
	produce(t, f.store, other, newTexts, "")
	approveCampaign(t, f, other)

	speeds := func() (sms, email float64) {
		c := readCampaign(t, f.store, id)
		if c.ByChannel == nil {
			t.Fatal("nothing by channel")
		}
		return c.ByChannel.SMS.PerSecond, c.ByChannel.Email.PerSecond
	}
	if sms, email := speeds(); sms != 0 || email != 0 {
		t.Errorf("nothing sent: %v and %v a second", sms, email)
	}

	inStates(t, f, id, "sms", []string{"sent", "sent", "sent", "sent", "sent", "sent", "failed", "sending", "queued", "queued"})
	inStates(t, f, id, "email", []string{"sent", "sent", "queued", "queued", "queued", "queued", "queued", "queued", "queued", "queued"})
	inStates(t, f, other, "sms", []string{"sent", "sent", "sent", "sent", "sent", "sent", "sent", "sent", "sent", "sent"})
	exec(t, f.pool, "UPDATE messages SET attempt = 2 WHERE state <> 'queued'")
	exec(t, f.pool, "INSERT INTO attempts (message_id, number, leased_at, sent_at, outcome) SELECT id, 1, now(), now(), 'unavailable' FROM messages WHERE state <> 'queued'")
	exec(t, f.pool, "INSERT INTO attempts (message_id, number, leased_at) SELECT id, 2, now() FROM messages WHERE state <> 'queued'")

	// The rows are written again until they were read soon enough: a slow
	// machine must not push them out of the 5 s.
	for try := 0; ; try++ {
		start := time.Now()
		exec(t, f.pool, fmt.Sprintf(`UPDATE attempts a SET ended_at = CASE
					WHEN a.number = 1 THEN clock_timestamp()
					WHEN m.nth = 1 AND m.channel = 'sms' THEN clock_timestamp() - interval '1 minute'
					WHEN m.nth = 2 AND m.channel = 'sms' THEN clock_timestamp() + interval '1 hour'
					WHEN m.channel = 'email' THEN clock_timestamp() - interval '5.1 seconds'
					ELSE clock_timestamp() - interval '1 second' END,
				outcome = CASE WHEN a.number = 1 THEN 'unavailable' WHEN m.state = 'failed' THEN 'refused'
					WHEN m.state = 'sending' THEN 'unknown' WHEN m.nth = 3 THEN 'found' ELSE 'accepted' END
			FROM (SELECT id, channel, state, campaign_id, row_number() OVER (PARTITION BY campaign_id, channel ORDER BY id) AS nth
				FROM messages) m
			WHERE m.id = a.message_id AND %d > 0`, id))
		sms, email := speeds()
		if time.Since(start) > 3*time.Second && try < 5 {
			continue
		}
		// Of six that were sent, one long ago and one ahead of the clock.
		if sms != 0.8 || email != 0 {
			t.Errorf("%v and %v a second, want 0.8 and 0", sms, email)
		}
		return
	}
}

// Row 7: the page and the list say the same.
func TestWhereTheSendingStands(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		states []string // of the two messages
		stop   bool     // before the last state is reached
		want   db.SendState
	}{
		"nothing sent yet":                 {[]string{"queued", "queued"}, false, db.SendRunning},
		"one on its way":                   {[]string{"sent", "sending"}, false, db.SendRunning},
		"one queued":                       {[]string{"sent", "queued"}, false, db.SendRunning},
		"all final":                        {[]string{"failed", "uncertain"}, false, db.SendCompleted},
		"stopped, one on its way":          {[]string{"cancelled", "sending"}, true, db.SendStopping},
		"stopped":                          {[]string{"cancelled", "sent"}, true, db.SendStopped},
		"stopped when nothing was waiting": {[]string{"sent", "sent"}, true, db.SendCompleted},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, customer{})
			id := izmirCampaign(t, f, "a brief")
			if s := readCampaign(t, f.store, id).SendState; s != "" {
				t.Errorf("not approved: %q", s)
			}
			approveCampaign(t, f, id)
			var ids []int64
			var n int64
			forEachRow(t, f.pool, "SELECT id FROM messages ORDER BY id", []any{&n}, func() { ids = append(ids, n) })
			for i, state := range c.states {
				if state != "queued" && state != "cancelled" {
					exec(t, f.pool, fmt.Sprintf("UPDATE messages SET state = 'sending' WHERE id = %d", ids[i]))
				}
			}
			if c.stop {
				if _, err := f.store.Stop(context.Background(), id); err != nil {
					t.Fatal(err)
				}
			}
			for i, state := range c.states {
				if state != "queued" && state != "cancelled" && state != "sending" {
					exec(t, f.pool, fmt.Sprintf("UPDATE messages SET state = '%s' WHERE id = %d", state, ids[i]))
				}
			}
			if s := readCampaign(t, f.store, id).SendState; s != c.want {
				t.Errorf("the campaign is %q, want %q", s, c.want)
			}
			list, err := f.store.Campaigns(context.Background())
			if err != nil || len(list) != 1 || list[0].SendState != c.want {
				t.Errorf("the list has %+v %v, want %q", list, err, c.want)
			}
		})
	}
}
