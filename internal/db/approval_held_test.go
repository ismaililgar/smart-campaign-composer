package db_test

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
)

// waiting counts the statements of this database that wait for a lock.
const waiting = `SELECT count(*)::int FROM pg_stat_activity
	WHERE datname = current_database() AND wait_event_type = 'Lock'`

// Rows 39 and 50, path 6: nothing changes a campaign between the checks of an
// approval and its end.
func TestNothingChangesACampaignWhileItIsApproved(t *testing.T) {
	ctx := context.Background()
	for name, change := range map[string]func(store *db.Store, id int64, version int) error{
		"turning SMS off": func(store *db.Store, id int64, version int) error {
			_, err := store.SetChannels(ctx, id, version, content.Channels{Email: true})
			return err
		},
		"producing again": func(store *db.Store, id int64, version int) error {
			_, err := store.ClaimContent(ctx, id, version)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, id := approvable(t, "a brief")
			a := seen(t, f.store, id)
			before := readCampaign(t, f.store, id)
			store := wideStore(t, f.pool)

			// Another connection holds the messages, so that the approval stops
			// in the middle.
			held, err := f.pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer held.Rollback(ctx)
			if _, err := held.Exec(ctx, "LOCK TABLE messages IN EXCLUSIVE MODE"); err != nil {
				t.Fatal(err)
			}
			approval := make(chan error, 1)
			go func() {
				_, err := store.Approve(ctx, id, a, now)
				approval <- err
			}()
			waitForLocks(t, f.pool, 1)

			changed := make(chan error, 1)
			go func() { changed <- change(store, id, a.Version) }()
			// Until the change waits behind the approval, or has given up.
			var changeErr error
			returned := false
			for deadline := time.Now().Add(10 * time.Second); !returned && queryInt(t, f.pool, waiting) < 2; {
				select {
				case changeErr = <-changed:
					returned = true
				case <-time.After(10 * time.Millisecond):
				}
				if time.Now().After(deadline) {
					t.Fatal("the change neither waits nor returns")
				}
			}
			if returned && changeErr == nil {
				t.Error("it succeeded while the approval was held")
			}

			if err := held.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			deadline := time.After(10 * time.Second)
			select {
			case err := <-approval:
				if err != nil {
					t.Fatalf("approval: %v", err)
				}
			case <-deadline:
				t.Fatal("the approval does not end")
			}
			if !returned {
				select {
				case changeErr = <-changed:
				case <-deadline:
					t.Fatal("the change does not end")
				}
			}
			if !errors.Is(changeErr, db.ErrApproved) {
				t.Errorf("the change: %v, want %v", changeErr, db.ErrApproved)
			}

			after := readCampaign(t, f.store, id)
			if after.Channels != before.Channels || after.Version != before.Version || after.Texts != before.Texts {
				t.Errorf("after: %+v %d %+v, want %+v %d %+v", after.Channels, after.Version, after.Texts,
					before.Channels, before.Version, before.Texts)
			}
			want := owed(t, f.pool, []int{1, 2, 3}, bothChannels, personalTexts)
			if got := messagesOf(t, f.pool, id); !maps.Equal(got, want) {
				t.Errorf("messages %v, want %v", got, want)
			}
		})
	}
}
