package db_test

import (
	"context"
	"maps"
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
)

// Rows 24, 25 and 41: after "produce again" failed or was cut off, the earlier
// text can be approved, by whoever read the campaign since.
func TestTheEarlierTextCanBeApprovedAfterAProductionThatGaveNothing(t *testing.T) {
	ctx := context.Background()
	for name, end := range map[string]func(t *testing.T, f fixture, c db.Campaign){
		"failed": func(t *testing.T, f fixture, c db.Campaign) {
			other := content.Texts{SMS: "yeni", Subject: "yeni", Body: "yeni"}
			if err := f.store.FinishContent(ctx, c.ID, c.ContentAttempt, other, "bir sorun"); err != nil {
				t.Fatalf("fail the production: %v", err)
			}
		},
		"stopped": func(t *testing.T, f fixture, c db.Campaign) {
			if err := f.store.EndContent(ctx, c.ID, c.ContentAttempt); err != nil {
				t.Fatalf("end the production: %v", err)
			}
		},
		"past its end": func(t *testing.T, f fixture, c db.Campaign) {
			exec(t, f.pool, "UPDATE campaigns SET content_ends_at = now()")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, id := approvable(t, "a brief")
			before := seen(t, f.store, id)
			end(t, f, claim(t, f.store, id))
			notApproved(t, f, "the version from before the production", id, before, now, db.ErrOldVersion)

			after := seen(t, f.store, id)
			r := approve(t, f.store, id, after)
			want := owed(t, f.pool, []int{1, 2, 3}, bothChannels, personalTexts)
			if got := messagesOf(t, f.pool, id); !maps.Equal(got, want) || r.SMS != 2 || r.Email != 2 {
				t.Errorf("receipt %+v, messages %v, want the earlier text %v", r, got, want)
			}
		})
	}
}
