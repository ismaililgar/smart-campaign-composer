package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Row 50, path 3: an approval is not lost with the browser that asked for it.
func TestAnApprovalGoesOnWhenTheBrowserLeaves(t *testing.T) {
	ctx := context.Background()
	s := newSite(t, fixedTexts("sms"))
	for i, permits := range [][2]bool{{true, true}, {true, false}, {false, true}} {
		s.exec(t, `INSERT INTO people VALUES ($1, 'Ayşe', 'Yılmaz', 'İzmir', $2, $3, $4, $5, now())`,
			i+1, fmt.Sprintf("k%d@example.com", i+1), fmt.Sprintf("+900000000%03d", i+1), permits[0], permits[1])
	}
	id, version := s.ready(t, simpleBrief)
	path := fmt.Sprintf("/api/campaigns/%d/approval", id)
	body := fmt.Sprintf(`{"version":%d,"list":%q,"repeats":[]}`, version, s.approval(t, id).List)

	// Another connection holds the messages, so that the approval stops in the
	// middle.
	held, err := s.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Rollback(ctx)
	if _, err := held.Exec(ctx, "LOCK TABLE messages IN EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	browser, leave := context.WithCancel(ctx)
	defer leave()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		r := httptest.NewRequest("POST", path, strings.NewReader(body)).WithContext(browser)
		s.handler.ServeHTTP(httptest.NewRecorder(), r)
	}()
	waits := func() (n int) {
		err := s.owner.QueryRow(ctx, `SELECT count(*)::int FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for deadline := time.Now().Add(10 * time.Second); waits() < 1; time.Sleep(10 * time.Millisecond) {
		select {
		case <-ended:
			t.Fatal("the approval ended without waiting for the messages")
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("the approval does not wait for the messages")
		}
	}

	leave()
	// A request that ends with its browser gives up at once; one second is
	// given for that to show.
	select {
	case <-ended:
		t.Fatal("the approval was given up when the browser left")
	case <-time.After(time.Second):
	}
	if n := waits(); n != 1 {
		t.Fatalf("%d statements wait after the browser left, want the approval", n)
	}

	if err := held.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("the approval does not end")
	}
	var all, different int
	err = s.owner.QueryRow(ctx, `SELECT count(*)::int, count(DISTINCT (person_id, channel))::int
		FROM messages WHERE campaign_id = $1`, id).Scan(&all, &different)
	if err != nil || all != 4 || different != 4 {
		t.Errorf("%d messages, %d different, %v; want 4 of each", all, different, err)
	}
	if c := s.campaign(t, id); c.Approved == nil || c.Approved.SMS != 2 || c.Approved.Email != 2 {
		t.Errorf("campaign %+v, want it approved", c.Approved)
	}

	rec := s.request("POST", path, body, nil)
	var receipt struct{ SMS, Email int }
	if err := json.Unmarshal(rec.Body.Bytes(), &receipt); rec.Code != 200 || err != nil ||
		receipt.SMS != 2 || receipt.Email != 2 {
		t.Errorf("the same approval again: %d %s, want the receipt", rec.Code, rec.Body)
	}
	if err := s.owner.QueryRow(ctx, "SELECT count(*)::int FROM messages").Scan(&all); err != nil || all != 4 {
		t.Errorf("%d messages after it, %v; want 4", all, err)
	}
}
