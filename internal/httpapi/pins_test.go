package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
)

// asking returns an LLM that shows each request to look and understands none.
func asking(look func(context.Context, llm.Request)) httpapi.LLM {
	return httpapi.LLM{Client: client(func(ctx context.Context, r llm.Request) (llm.Response, error) {
		look(ctx, r)
		return llm.Response{}, llm.ErrNotRecognized
	})}
}

// Test 33: an attempt works for 60 s, less than the 70 s it has in the database.
func TestAnAttemptWorksForAtMost60Seconds(t *testing.T) {
	left := make(chan time.Duration, 1)
	s := newSite(t, asking(func(ctx context.Context, _ llm.Request) {
		deadline, ok := ctx.Deadline()
		if !ok {
			left <- 0
			return
		}
		left <- time.Until(deadline)
	}))
	s.settled(t, s.post(t, "a brief"))
	if d := <-left; d <= 50*time.Second || d > 60*time.Second {
		t.Errorf("the LLM has %v, want at most 60 s and about that", d)
	}
}

// Test 30: the numbers say when everyone is covered.
func TestTheNumbersSayThatEveryoneIsCovered(t *testing.T) {
	s := newSite(t, httpapi.LLM{})
	s.exec(t, `INSERT INTO people VALUES
		(1, 'Ada', 'Er', 'İzmir', 'a@x.example', '+900000000001', true, false, '2025-01-01')`)
	s.exec(t, `INSERT INTO campaigns (brief, state, rule) VALUES ('a brief', 'ready', '{"version":1,"everyone":true}')`)
	var list struct{ Campaigns []campaign }
	s.send(t, "GET", "/api/campaigns", "", 200, &list)
	body := s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d/recipients", list.Campaigns[0].ID), "", 200, nil)
	const want = `{"selected":{"sms":1,"email":0,"total":1},"reachable":{"sms":1,"email":0,"total":1},"everyone":true}`
	if strings.TrimSpace(body) != want {
		t.Errorf("recipients %s, want %s", body, want)
	}
}

// Test 17: the LLM is told today's date in Türkiye.
func TestTheLLMIsToldTodayInTurkiye(t *testing.T) {
	first := make(chan string, 1)
	s := newSite(t, asking(func(_ context.Context, r llm.Request) { first <- r.Messages[0].Text }))
	day := func() string {
		d := calendar.Today(time.Now())
		return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day)
	}
	before := day()
	s.settled(t, s.post(t, "a brief"))
	after := day()
	var message struct{ Today string }
	if err := json.Unmarshal([]byte(<-first), &message); err != nil {
		t.Fatal(err)
	}
	if message.Today != before && message.Today != after {
		t.Errorf("today is %q, want %q", message.Today, after)
	}
}

// Test 33: a brief that arrives when the process has stopped preparing.
func TestABriefAfterStopIsStoredAndNotPrepared(t *testing.T) {
	var asked atomic.Int32
	s := newSite(t, asking(func(context.Context, llm.Request) { asked.Add(1) }))
	s.jobs.Stop()
	id := s.post(t, "a brief")
	s.jobs.Stop() // waits for whatever was started all the same
	if n := asked.Load(); n != 0 {
		t.Errorf("the LLM was asked %d times", n)
	}
	if c := s.get(t, id); c.State != "interrupted" || !c.CanRetry {
		t.Errorf("got %+v, want it interrupted", c)
	}
	s.send(t, "POST", fmt.Sprintf("/api/campaigns/%d/segment", id), "", 202, nil)
}
