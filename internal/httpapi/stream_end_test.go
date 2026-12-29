package httpapi_test

import (
	"context"
	"testing"
	"time"
)

// The page reads the campaign when the stream ends, so the end comes only once
// the text is stored. Here the database keeps the text waiting.
func TestTheStreamEndsOnlyOnceTheTextIsStored(t *testing.T) {
	t.Parallel()
	s := newSteered(t)
	id, version := s.ready(t, simpleBrief)
	u := s.writing(t, id, version)
	r := s.read(t, id)
	u.give(t, `{"sms":"yeni"`)
	r.until(t, texts{SMS: "yeni"})

	// The record of the call, written before the text, may still refer to the row.
	ctx := context.Background()
	tx, err := s.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT FROM campaigns WHERE id = $1 FOR NO KEY UPDATE", id); err != nil {
		t.Fatal(err)
	}
	u.finish(t, textsOf("yeni", "yeni", "yeni"), nil)
	wait := time.After(500 * time.Millisecond)
	for waiting := true; waiting; {
		select {
		case e, open := <-r.events:
			if !open || e.kind != "text" {
				t.Fatalf("event %+v (open %v) while the text is not stored", e, open)
			}
		case <-wait:
			waiting = false
		}
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	r.ends(t)
	if c := s.campaign(t, id).Content; c.State != "ready" || c.SMS != "yeni" {
		t.Errorf("after the end: %+v, want the new text", c)
	}
}
