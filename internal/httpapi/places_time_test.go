package httpapi_test

import (
	"context"
	"testing"
	"time"

	"campaign-composer/internal/llm"
)

// Row 15, path 8: five answers that stand still take every place, until their
// 60 s are over. This test takes as long.
func TestThePlacesAreFreeAgainWhenTheTimeIsOver(t *testing.T) {
	t.Parallel()
	s := named(t, "m", func(ctx context.Context, _ llm.Request) (llm.Response, error) {
		<-ctx.Done()
		return llm.Response{}, &llm.CallError{Kind: llm.Busy, Err: ctx.Err()}
	})
	began := time.Now()
	for range 5 {
		s.post(t, "a brief")
	}
	send := func() int { return s.request("POST", "/api/campaigns", `{"brief":"one more"}`, nil).Code }
	if code := send(); code != 429 {
		t.Fatalf("a sixth brief: %d, want 429", code)
	}
	for send() != 201 {
		if time.Since(began) > 75*time.Second {
			t.Fatal("no place is free 15 s after the end of the work")
		}
		time.Sleep(200 * time.Millisecond)
	}
	if took := time.Since(began); took < 55*time.Second {
		t.Errorf("a place was free after %s, before the work was over", took)
	}
}
