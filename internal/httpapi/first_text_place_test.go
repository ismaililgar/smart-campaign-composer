package httpapi_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/llm"
)

// Row 13: the first text of a segment keeps the place of the segment. The model
// answers the segments at once and holds only the texts, so five held calls are
// five texts.
func TestFiveFirstTextsTakeAllPlaces(t *testing.T) {
	t.Parallel()
	g := &gate{out: make(chan ends)}
	s := named(t, "m", func(ctx context.Context, r llm.Request) (llm.Response, error) {
		if r.Output == nil {
			return calls(composer.ProposeSegment, everyoneRule)(ctx, r)
		}
		return g.Respond(ctx, r)
	})
	for n := range places {
		s.post(t, fmt.Sprintf("brief %d", n))
	}
	g.holds(t, places)
	// A place that is given back too early is free after a moment.
	for range 20 {
		s.full(t, "while five first texts are written")
		if t.Failed() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	g.release(t, places, asText)
	if rec := s.eventually(t, newBrief("later")); rec.Code != 201 {
		t.Errorf("a brief after the texts: %d %s, want 201", rec.Code, rec.Body)
	}
}
