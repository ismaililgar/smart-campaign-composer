package httpapi_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/db"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
)

type madeBy struct {
	SegmentBy string `json:"segment_by"`
	Content   struct {
		By    string `json:"by"`
		Typed bool   `json:"typed"`
	} `json:"content"`
}

func (s site) madeBy(t *testing.T, when string, id int64, segment, texts string, typed bool) {
	t.Helper()
	var got madeBy
	s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", id), "", 200, &got)
	if got.SegmentBy != segment || got.Content.By != texts || got.Content.Typed != typed {
		t.Errorf("%s: segment by %q, texts by %q, typed %t; want %q, %q, %t",
			when, got.SegmentBy, got.Content.By, got.Content.Typed, segment, texts, typed)
	}
}

// Row 17: the names are those of what is stored, not of the model that answers
// now or that was asked last.
func TestACampaignNamesWhoMadeItsSegmentAndItsTexts(t *testing.T) {
	t.Parallel()
	fails := false
	model := func(_ context.Context, r llm.Request) (llm.Response, error) {
		switch {
		case fails:
			return llm.Response{}, errors.New("no")
		case r.Output != nil:
			return llm.Response{Text: numbered(1)}, nil
		}
		return calls(composer.ProposeSegment, `{"everyone":true,"items":[]}`)(context.Background(), r)
	}
	mock := named(t, "mock", model)
	mock.exec(t, `INSERT INTO people VALUES
		(1, 'Ayşe', 'Yılmaz', 'Van', 'a@example.com', '+900000000001', true, true, '2025-01-02 10:00+03')`)
	id := mock.post(t, simpleBrief)
	mock.content(t, id, "ready")
	mock.madeBy(t, "by the mock", id, "mock", "mock", false)

	// The same campaign after a start with Claude.
	real := mock.restarted(t, client(model), func(s *db.Store) httpapi.CampaignStore {
		s.Model = "claude-test"
		return s
	})
	real.madeBy(t, "another model answers now", id, "mock", "mock", false)

	fails = true
	real.produceAgain(t, id, real.campaign(t, id).Version)
	real.content(t, id, "failed")
	real.madeBy(t, "a new text failed", id, "mock", "mock", false)

	fails = false
	real.produceAgain(t, id, real.campaign(t, id).Version)
	version := real.content(t, id, "ready").Version
	real.madeBy(t, "a new text", id, "mock", "claude-test", false)

	real.send(t, "PUT", fmt.Sprintf("/api/campaigns/%d/texts", id), 
		fmt.Sprintf(`{"version":%d,"sms":"elle","subject":"elle","body":"elle"}`, version), 200, nil)
	real.madeBy(t, "a text typed over it", id, "mock", "claude-test", true)

	var preview struct{ List string }
	path := fmt.Sprintf("/api/campaigns/%d/approval", id)
	real.send(t, "GET", path, "", 200, &preview)
	real.send(t, "POST", path, fmt.Sprintf(`{"version":%d,"list":%q,"repeats":[]}`, version+1, preview.List), 200, nil)
	real.madeBy(t, "approved", id, "mock", "claude-test", true)
}

// Row 17: a second attempt by another model, and texts that no model wrote.
func TestTheNamesOfASecondAttemptAndOfTypedTexts(t *testing.T) {
	t.Parallel()
	broken := func(context.Context, llm.Request) (llm.Response, error) { return llm.Response{}, errors.New("no") }
	mock := named(t, "mock", broken)
	id := mock.post(t, simpleBrief)
	if c := mock.settled(t, id); c.State != "failed" {
		t.Fatalf("state %s, want failed", c.State)
	}
	real := mock.restarted(t, client(func(ctx context.Context, r llm.Request) (llm.Response, error) {
		if r.Output != nil {
			return broken(ctx, r)
		}
		return calls(composer.ProposeSegment, `{"everyone":true,"items":[]}`)(ctx, r)
	}), func(s *db.Store) httpapi.CampaignStore {
		s.Model = "claude-test"
		return s
	})
	real.send(t, "POST", fmt.Sprintf("/api/campaigns/%d/segment", id), "", 202, nil)
	version := real.content(t, id, "failed").Version
	real.madeBy(t, "no text yet", id, "claude-test", "", false)
	real.send(t, "PUT", fmt.Sprintf("/api/campaigns/%d/texts", id),
		fmt.Sprintf(`{"version":%d,"sms":"elle","subject":"elle","body":"elle"}`, version), 200, nil)
	real.madeBy(t, "typed without any model", id, "claude-test", "", true)
}
