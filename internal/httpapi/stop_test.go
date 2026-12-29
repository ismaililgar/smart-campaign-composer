package httpapi_test

// POST /api/campaigns/{id}/stop.

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"sync"
	"testing"
)

type counted struct {
	Queued, Sending, Sent, Failed, Skipped, Uncertain, Cancelled int
	Completed, Stopped                                           bool
}

// approve approves a ready campaign, also a repeat of an earlier one.
func (s site) approve(t *testing.T, id int64, version int) {
	t.Helper()
	p := s.approval(t, id)
	repeats := make([]int64, len(p.Repeats))
	for i, r := range p.Repeats {
		repeats[i] = r.ID
	}
	body, _ := json.Marshal(map[string]any{"version": version, "list": p.List, "repeats": repeats})
	s.send(t, "POST", fmt.Sprintf("/api/campaigns/%d/approval", id), string(body), 200, nil)
}

// progressIn reads the progress of an answer: of a campaign, or by itself.
func progressIn(t *testing.T, rec *httptest.ResponseRecorder) counted {
	t.Helper()
	var body struct {
		Progress *counted
		counted
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); rec.Code != 200 || err != nil {
		t.Errorf("%d %s, want 200", rec.Code, rec.Body)
	}
	if body.Progress != nil {
		return *body.Progress
	}
	return body.counted
}

// Rows 17 and 20, and path 12.
func TestTheStopEndpoint(t *testing.T) {
	s := newSite(t, fixedTexts("Merhaba {{first_name}}"))
	s.exec(t, `INSERT INTO people VALUES
		(1, 'Ada', 'Er', 'Van', 'a@x.example', '+900000000001', true, true, '2025-01-01'),
		(2, 'Can', 'Er', 'Van', 'b@x.example', '+900000000002', true, false, '2025-01-01')`)
	id, version := s.ready(t, "Herkese indirim gönder")
	stop := func(id any, headers map[string]string) *httptest.ResponseRecorder {
		return s.request("POST", fmt.Sprintf("/api/campaigns/%v/stop", id), "", headers)
	}
	stops := func() string {
		var rows string
		if err := s.owner.QueryRow(t.Context(), `SELECT coalesce(string_agg(campaign_id || ' ' || stopped_at,
			', ' ORDER BY campaign_id), '') FROM campaign_stops`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	read := func(id int64) counted {
		return progressIn(t, s.request("GET", fmt.Sprintf("/api/campaigns/%d", id), "", nil))
	}
	refusal(t, "unknown", stop(999, nil), 404)
	refusal(t, "no number", stop("abc", nil), 404)
	refusal(t, "not approved", stop(id, nil), 409)
	s.approve(t, id, version)
	refusal(t, "from another site", stop(id, map[string]string{"Sec-Fetch-Site": "cross-site"}), 403)
	if got := stops(); got != "" {
		t.Errorf("stops after refusals: %s", got)
	}

	// Running: one sent, one waiting, one queued.
	s.exec(t, "UPDATE messages SET state = 'sending' WHERE person_id = 1")
	s.exec(t, "UPDATE messages SET state = 'sent' WHERE person_id = 1 AND channel = 'email'")
	want := counted{Sending: 1, Sent: 1, Cancelled: 1, Stopped: true}
	if got := progressIn(t, stop(id, nil)); got != want {
		t.Errorf("running: %+v, want %+v", got, want)
	}
	first := stops()
	if got := read(id); got != want || first == "" {
		t.Errorf("the page reads %+v, rows %q", got, first)
	}
	if got := progressIn(t, stop(id, nil)); got != want || stops() != first {
		t.Errorf("stopped again: %+v, rows %q", got, stops())
	}
	// The last one is closed: still stopped, and a repeat still has no effect.
	s.exec(t, "UPDATE messages SET state = 'cancelled' WHERE state = 'sending'")
	want = counted{Sent: 1, Cancelled: 2, Completed: true, Stopped: true}
	if got := progressIn(t, stop(id, nil)); got != want || stops() != first {
		t.Errorf("stopped and over: %+v, want %+v, rows %q", got, want, stops())
	}

	// Completed: no row, and it does not say stopped.
	done, v := s.ready(t, "Herkese indirim gönder")
	s.approve(t, done, v)
	s.exec(t, "UPDATE messages SET state = 'sending' WHERE campaign_id = $1", done)
	s.exec(t, "UPDATE messages SET state = 'sent' WHERE campaign_id = $1", done)
	if got, want := progressIn(t, stop(done, nil)), (counted{Sent: 3, Completed: true}); got != want || stops() != first {
		t.Errorf("completed: %+v, want %+v, rows %q", got, want, stops())
	}

	// 20 at once.
	many, v := s.ready(t, "Herkese indirim gönder")
	s.approve(t, many, v)
	var wg sync.WaitGroup
	answers := make([]*httptest.ResponseRecorder, 20)
	for i := range answers {
		wg.Go(func() { answers[i] = stop(many, nil) })
	}
	wg.Wait()
	want = counted{Cancelled: 3, Completed: true, Stopped: true}
	for _, a := range answers {
		if got := progressIn(t, a); got != want {
			t.Fatalf("at once: %+v, want %+v", got, want)
		}
	}
	var rows int
	if err := s.owner.QueryRow(t.Context(), "SELECT count(*) FROM campaign_stops WHERE campaign_id = $1", many).
		Scan(&rows); err != nil || rows != 1 {
		t.Errorf("%d rows after 20 stops at once (%v)", rows, err)
	}
}
