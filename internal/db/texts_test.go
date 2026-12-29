package db_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

var typedTexts = content.Texts{SMS: "  elle SMS ", Subject: "elle konu ", Body: " elle\nmetin\n"}

// Row 8 and 13.
func TestSetTextsStoresWhatWasTypedWithANewVersion(t *testing.T) {
	ctx := context.Background()
	_, store := campaigns(t)
	id := readyCampaign(t, store, "a brief", segment.Everyone()).ID
	c := produce(t, store, id, oldTexts, "")

	save := func(what string, texts, want content.Texts) {
		t.Helper()
		got, err := store.SetTexts(ctx, id, c.Version, texts)
		if err != nil || got.ID != id || got.Version != c.Version+1 || got.Texts != want || !got.Typed {
			t.Fatalf("%s: %+v, %v; want version %d with %+v, typed", what, got, err, c.Version+1, want)
		}
		c = readCampaign(t, store, id)
		wantContent(t, what, c, db.ContentReady, want, "")
		if !c.Typed || c.Version != got.Version {
			t.Errorf("%s: typed %v, version %d", what, c.Typed, c.Version)
		}
	}
	save("all", typedTexts, typedTexts)
	save("the same with the current version", typedTexts, typedTexts)
	want := typedTexts
	want.Subject = "yalnız konu"
	save("a field not sent stays", content.Texts{Subject: want.Subject}, want)

	for _, on := range []content.Channels{{SMS: true}, {Email: true}} {
		var err error
		if c, err = store.SetChannels(ctx, id, c.Version, on); err != nil {
			t.Fatal(err)
		}
		if on.SMS {
			want.SMS = newTexts.SMS
		} else {
			want.Subject, want.Body = newTexts.Subject, newTexts.Body
		}
		save(fmt.Sprintf("only %+v is changed", on), newTexts, want)
	}
}

// Rows 9 and 10.
func TestSetTextsRefusalsAndRepeats(t *testing.T) {
	ctx := context.Background()
	pool, store := campaigns(t)
	ready := func() db.Campaign {
		return produce(t, store, readyCampaign(t, store, "a brief", segment.Everyone()).ID, oldTexts, "")
	}
	same := func(what string, id int64, version int, texts content.Texts, want error) {
		t.Helper()
		before := stored(t, pool, id)
		got, err := store.SetTexts(ctx, id, version, texts)
		if !errors.Is(err, want) || want == nil && got.ID != id {
			t.Errorf("%s: %+v, %v; want %v", what, got, err, want)
		}
		if stored(t, pool, id) != before {
			t.Errorf("%s: the row changed", what)
		}
	}

	c := ready()
	same("an old version", c.ID, c.Version-1, newTexts, db.ErrOldVersion)
	same("a version to come", c.ID, c.Version+1, newTexts, db.ErrOldVersion)
	same("old version, one field differs", c.ID, c.Version-1,
		content.Texts{SMS: oldTexts.SMS, Subject: oldTexts.Subject, Body: "başka"}, db.ErrOldVersion)
	same("old version, stored already", c.ID, c.Version-1, oldTexts, nil)

	running := claim(t, store, c.ID)
	same("while written", c.ID, running.Version, newTexts, db.ErrContentRunning)
	same("while written, equal", c.ID, running.Version, oldTexts, db.ErrContentRunning)
	same("while written, equal, old version", c.ID, c.Version, oldTexts, db.ErrContentRunning)

	c = ready()
	approveByHand(t, pool, c.ID)
	same("approved", c.ID, c.Version, newTexts, db.ErrApproved)
	same("approved, stored already", c.ID, c.Version-1, oldTexts, nil)

	other := create(t, store, "not ready")
	same("not ready", other.ID, other.Version, newTexts, db.ErrNotReady)
	if _, err := store.SetTexts(ctx, 999_999, 1, newTexts); !errors.Is(err, db.ErrNoCampaign) {
		t.Errorf("no campaign: %v", err)
	}
}

// Row 9.
func TestAProductionPastItsTimeIsNotTakenAfterASave(t *testing.T) {
	ctx := context.Background()
	pool, store := campaigns(t)
	id := readyCampaign(t, store, "a brief", segment.Everyone()).ID
	produce(t, store, id, oldTexts, "")
	running := claim(t, store, id)
	exec(t, pool, "UPDATE campaigns SET content_ends_at = now() - interval '1 second'")
	if _, err := store.SetTexts(ctx, id, running.Version, typedTexts); err != nil {
		t.Fatalf("save after the time passed: %v", err)
	}
	err := store.FinishContent(ctx, id, running.ContentAttempt, newTexts, "")
	if !errors.Is(err, db.ErrAttemptOver) {
		t.Errorf("the late result: %v, want ErrAttemptOver", err)
	}
	wantContent(t, "after both", readCampaign(t, store, id), db.ContentReady, typedTexts, "")
}

// Row 9.
func TestASaveAgainstAnApprovalQueuesOnlyWhatWasApproved(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, customer{}, customer{noSMS: true}, customer{noEmail: true})
	want := owed(t, f.pool, []int{1, 2, 3}, bothChannels, personalTexts)
	var saves, approvals int
	for i := range 30 {
		id := izmirCampaign(t, f, fmt.Sprintf("brief %d", i))
		a := seen(t, f.store, id)
		var saveErr, approveErr error
		var wg sync.WaitGroup
		delay := time.Duration(i-15) * 2 * time.Millisecond
		wg.Go(func() {
			time.Sleep(delay)
			_, saveErr = f.store.SetTexts(ctx, id, a.Version, newTexts)
		})
		wg.Go(func() {
			time.Sleep(-delay)
			_, approveErr = f.store.Approve(ctx, id, a, now)
		})
		wg.Wait()
		got := messagesOf(t, f.pool, id)
		switch {
		case saveErr == nil && errors.Is(approveErr, db.ErrOldVersion):
			saves++
			if len(got) != 0 {
				t.Fatalf("round %d: the save won and %d messages are queued", i, len(got))
			}
		case approveErr == nil && (errors.Is(saveErr, db.ErrApproved) || errors.Is(saveErr, db.ErrOldVersion)):
			approvals++
			if fmt.Sprint(got) != fmt.Sprint(want) || readCampaign(t, f.store, id).Texts != personalTexts {
				t.Fatalf("round %d: queued %v, want %v", i, got, want)
			}
		default:
			t.Fatalf("round %d: save %v, approval %v; want one to win", i, saveErr, approveErr)
		}
	}
	if saves == 0 || approvals == 0 {
		t.Errorf("%d saves and %d approvals won; both orders are to be tried", saves, approvals)
	}
}
