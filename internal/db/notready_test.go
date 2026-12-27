package db_test

import (
	"context"
	"errors"
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
)

// Rows 21, 26, 34 and 42: without a ready segment nothing of the content or the
// approval is taken.
func TestWithoutAReadySegmentEverythingIsRefused(t *testing.T) {
	ctx := context.Background()
	pool, store := campaigns(t)
	for name, c := range map[string]struct {
		state       db.State
		interrupted bool
	}{
		"preparing": {db.Preparing, false}, "interrupted": {db.Preparing, true}, "question": {db.Question, false},
		"unsupported": {db.Unsupported, false}, "not recognized": {db.NotRecognized, false}, "failed": {db.Failed, false},
	} {
		campaign := create(t, store, "a brief")
		switch {
		case c.interrupted:
			if err := store.EndAttempt(ctx, campaign.ID, campaign.Attempt); err != nil {
				t.Fatal(err)
			}
		case c.state != db.Preparing:
			if err := store.FinishAttempt(ctx, campaign.ID, campaign.Attempt, db.Outcome{State: c.state}); err != nil {
				t.Fatal(err)
			}
		}
		before := stored(t, pool, campaign.ID)
		refused := func(what string, err error) {
			t.Helper()
			if !errors.Is(err, db.ErrNotReady) {
				t.Errorf("%s, %s: %v, want ErrNotReady", name, what, err)
			}
			if stored(t, pool, campaign.ID) != before {
				t.Errorf("%s, %s: the campaign changed", name, what)
			}
		}
		_, err := store.ClaimContent(ctx, campaign.ID, 1)
		refused("claim", err)
		for _, on := range []content.Channels{{SMS: true}, {Email: true}, bothChannels} {
			_, err = store.SetChannels(ctx, campaign.ID, 1, on)
			refused("channels", err)
		}
		_, err = store.Preview(ctx, campaign.ID, now)
		refused("preview", err)
		_, err = store.Approve(ctx, campaign.ID, db.Approval{Version: 1, List: "x"}, now)
		refused("approval", err)
	}
	if n := queryInt(t, pool, "SELECT count(*) FROM messages"); n != 0 {
		t.Errorf("%d messages", n)
	}
}
