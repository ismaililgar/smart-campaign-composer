package db_test

import (
	"context"
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
	"campaign-composer/internal/llm"
)

// Row 16: every number of a call stands in its own column.
func TestACallIsStoredAsItWas(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool, store := campaigns(t)
	store.Model = "a-model"
	c := create(t, store, "a brief")
	err := store.RecordCall(ctx, db.Call{Campaign: c.ID, Purpose: db.ForContent, Attempt: 7, Ended: db.TimeOver,
		Usage: llm.Usage{Input: 1, Output: 2, CacheRead: 3, CacheWrite: 4}})
	if err != nil {
		t.Fatal(err)
	}
	var got string
	err = pool.QueryRow(ctx, `SELECT concat_ws(' ', campaign_id = $1, purpose, attempt, model, input_tokens,
		output_tokens, cache_read_tokens, cache_write_tokens, ended) FROM llm_calls`, c.ID).Scan(&got)
	if want := "t content 7 a-model 1 2 3 4 time_over"; err != nil || got != want {
		t.Errorf("stored %q, %v; want %q", got, err, want)
	}
}

// Row 17: a name belongs to what is stored, not to the last try.
func TestAResultNamesTheModelThatMadeIt(t *testing.T) {
	t.Parallel()
	_, store := campaigns(t)
	names := func(what string, c db.Campaign, segment, texts string) {
		t.Helper()
		if c.SegmentBy != segment || c.ContentBy != texts {
			t.Errorf("%s: segment by %q and texts by %q, want %q and %q", what, c.SegmentBy, c.ContentBy, segment, texts)
		}
	}
	store.Model = "first"
	id := readyCampaign(t, store, "a brief", everyKind(t)[0]).ID
	names("a segment", readCampaign(t, store, id), "first", "")
	names("texts", produce(t, store, id, oldTexts, ""), "first", "first")
	store.Model = "second"
	names("a failed text", produce(t, store, id, content.Texts{}, "no"), "first", "first")
	names("a new text", produce(t, store, id, newTexts, ""), "first", "second")
}
