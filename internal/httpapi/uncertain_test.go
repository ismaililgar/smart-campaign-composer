package httpapi_test

// Row 21 over HTTP: the campaign, the stop, the stream and /metrics.

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"
)

// decoded is a JSON object as it was sent, so that a field left out shows.
func decoded(t *testing.T, raw []byte) (m map[string]any) {
	t.Helper()
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("%q: %v", raw, err)
	}
	return m
}

func (s site) progressNow(t *testing.T, id int64) map[string]any {
	t.Helper()
	var c struct {
		Progress json.RawMessage `json:"progress"`
	}
	s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", id), "", 200, &c)
	return decoded(t, c.Progress)
}

func wantProgress(t *testing.T, when string, got map[string]any, numbers map[string]any) {
	t.Helper()
	want := map[string]any{"queued": 0.0, "sending": 0.0, "sent": 0.0, "failed": 0.0, "skipped": 0.0,
		"uncertain": 0.0, "completed": false}
	for name, n := range numbers {
		want[name] = n
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: progress %v, want %v", when, got, want)
	}
}

// loseAnswers makes the SMS of person 1 one whose answer was lost and that of
// person 2 one whose worker died; the email is on its way.
func (s site) loseAnswers(t *testing.T) {
	t.Helper()
	s.exec(t, "UPDATE messages SET state = 'sending', attempt = 1, next_at = now() + interval '50 seconds'")
	s.exec(t, "UPDATE messages SET next_at = now() - interval '1 second' WHERE channel = 'sms' AND person_id = 2")
	s.exec(t, `INSERT INTO attempts (message_id, number, leased_at, ended_at, outcome)
		SELECT id, 1, now(), CASE WHEN channel = 'sms' AND person_id = 1 THEN now() END,
			CASE WHEN channel = 'sms' AND person_id = 1 THEN 'unknown' END FROM messages`)
}

func TestALostAnswerIsUncertainEverywhereUntilItIsFinal(t *testing.T) {
	w, id := newWatched(t)
	w.loseAnswers(t)
	open := map[string]any{"sending": 1.0, "uncertain": 2.0, "uncertain_open": 2.0}

	wantProgress(t, "read", w.progressNow(t, id), open)
	var c struct {
		ByChannel map[string]map[string]any `json:"by_channel"`
	}
	w.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", id), "", 200, &c)
	for channel, want := range map[string][]any{"sms": {0.0, 2.0}, "email": {1.0, 0.0}} {
		got := []any{c.ByChannel[channel]["sending"], c.ByChannel[channel]["uncertain"]}
		if !slices.Equal(got, want) {
			t.Errorf("%s: sending, uncertain = %v, want %v", channel, got, want)
		}
	}
	first := w.watch(t, id).summary(t)
	wantProgress(t, "stream", decoded(t, first.Progress), open)
	if first.StateText != "Gönderiliyor" {
		t.Errorf("state %q", first.StateText)
	}
	sameLines(t, samples(t, w.metrics(t)), linesOf(
		totals{uncertain: 2, queue: 2}, totals{sending: 1, queue: 1}))

	open["stopped"] = true
	stop := w.send(t, "POST", fmt.Sprintf("/api/campaigns/%d/stop", id), "", 200, nil)
	wantProgress(t, "stop", decoded(t, []byte(stop)), open)

	w.exec(t, "UPDATE messages SET state = 'sent' WHERE channel = 'email'")
	w.exec(t, "UPDATE messages SET state = 'sent' WHERE person_id = 1 AND channel = 'sms'")
	wantProgress(t, "one open", w.progressNow(t, id),
		map[string]any{"sent": 2.0, "uncertain": 1.0, "uncertain_open": 1.0, "stopped": true})
	// Uncertain for good: still counted, no longer open, and completed.
	w.exec(t, "UPDATE messages SET state = 'uncertain' WHERE state = 'sending'")
	wantProgress(t, "over", w.progressNow(t, id),
		map[string]any{"sent": 2.0, "uncertain": 1.0, "stopped": true, "completed": true})
}
