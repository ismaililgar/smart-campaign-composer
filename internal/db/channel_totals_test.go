package db_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"campaign-composer/internal/db"
)

// Row 9: what counts as a retry and as a 429. Each SMS has the outcomes of its
// attempts, "" for one without a result; the last is the current one.
func TestTheTotalsOfEveryChannel(t *testing.T) {
	t.Parallel()
	histories := []struct {
		state    string
		outcomes []string
	}{
		{"sent", []string{"accepted"}},
		{"sent", []string{"unavailable", "accepted"}},                  // one retry
		{"sent", []string{"rate_limited", "rate_limited", "accepted"}}, // two
		{"sent", []string{"not_sent", "accepted"}},                     // the first was never sent
		{"sent", []string{"unknown", "no_answer", "found"}},            // asked about, not sent again
		{"sent", []string{"", "accepted"}},                             // its first worker died: one
		{"sending", []string{"unavailable", ""}},                       // uncertain: the 503 may have arrived
		{"failed", []string{"unknown", "refused"}},                     // one
		{"skipped", []string{"no_permission"}},
		{"queued", nil},
		{"queued", nil},
	}
	f := newFixture(t, make([]customer, len(histories))...)
	id := izmirCampaign(t, f, "a brief")
	totals := func() []db.ChannelTotals {
		t.Helper()
		got, err := f.store.Totals(context.Background()) // with the rights of the app
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	states := func(more map[db.MessageState]int) map[db.MessageState]int {
		all := map[db.MessageState]int{"queued": 0, "sending": 0, "sent": 0, "failed": 0, "skipped": 0, "uncertain": 0, "cancelled": 0}
		for state, n := range more {
			all[state] = n
		}
		return all
	}
	if got, want := totals(), []db.ChannelTotals{{Channel: "sms", States: states(nil)}, {Channel: "email", States: states(nil)}}; !reflect.DeepEqual(got, want) {
		t.Errorf("no message: %+v, want %+v", got, want)
	}

	approveCampaign(t, f, id)
	var sms []string
	for _, h := range histories {
		sms = append(sms, h.state)
	}
	inStates(t, f, id, "sms", sms)
	for i, h := range histories {
		message := fmt.Sprintf("(SELECT id FROM messages WHERE channel = 'sms' ORDER BY id OFFSET %d LIMIT 1)", i)
		exec(t, f.pool, fmt.Sprintf("UPDATE messages SET attempt = %d WHERE id = %s", len(h.outcomes), message))
		for n, outcome := range h.outcomes {
			exec(t, f.pool, fmt.Sprintf(`INSERT INTO attempts (message_id, number, leased_at, outcome)
				VALUES (%s, %d, now(), nullif('%s', ''))`, message, n+1, outcome))
		}
	}
	want := []db.ChannelTotals{
		{Channel: "sms", Queue: 3, Retries: 5, Limited: 2,
			States: states(map[db.MessageState]int{"queued": 2, "uncertain": 1, "sent": 6, "failed": 1, "skipped": 1})},
		{Channel: "email", Queue: 11, States: states(map[db.MessageState]int{"queued": 11})},
	}
	if got := totals(); !reflect.DeepEqual(got, want) {
		t.Errorf("totals %+v, want %+v", got, want)
	}
}
