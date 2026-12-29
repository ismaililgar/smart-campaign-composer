package db_test

import (
	"context"
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// Row 13: a save ends an old problem; a new production ends that the texts were
// typed, a failed one does not.
func TestTypedAndTheProblemFollowTheTexts(t *testing.T) {
	ctx := context.Background()
	_, store := campaigns(t)
	id := readyCampaign(t, store, "a brief", segment.Everyone()).ID
	c := produce(t, store, id, content.Texts{}, "sorun")
	if _, err := store.SetTexts(ctx, id, c.Version, typedTexts); err != nil {
		t.Fatal(err)
	}
	wantContent(t, "a save after a problem", readCampaign(t, store, id), db.ContentReady, typedTexts, "")
	if c = produce(t, store, id, content.Texts{}, "sorun"); !c.Typed || c.Texts != typedTexts {
		t.Errorf("after a failed production: typed %v, %+v", c.Typed, c.Texts)
	}
	if c = produce(t, store, id, newTexts, ""); c.Typed || c.Texts != newTexts {
		t.Errorf("after a production: typed %v, %+v", c.Typed, c.Texts)
	}
}

// Row 11: also without the check of the endpoint, a text for a channel that is
// off is not stored.
func TestATextForAChannelThatIsOffIsNotStored(t *testing.T) {
	ctx := context.Background()
	_, store := campaigns(t)
	for _, on := range []content.Channels{{SMS: true}, {Email: true}} {
		id := readyCampaign(t, store, "a brief", segment.Everyone()).ID
		c := produce(t, store, id, oldTexts, "")
		c, err := store.SetChannels(ctx, id, c.Version, on)
		if err != nil {
			t.Fatal(err)
		}
		c, err = store.SetTexts(ctx, id, c.Version, typedTexts)
		want := typedTexts
		if on.SMS {
			want.Subject, want.Body = oldTexts.Subject, oldTexts.Body
		} else {
			want.SMS = oldTexts.SMS
		}
		if err != nil || c.Texts != want {
			t.Errorf("%+v: %+v, %v; want %+v", on, c.Texts, err, want)
		}
	}
}

// Row 14: the longest text is the one with the most letters, not the most bytes.
func TestTheLongestTextHasTheMostLetters(t *testing.T) {
	f := newFixture(t)
	short := namedPerson{first: "Aşığışığ", last: "Er", city: "Van", noEmail: true} // 8 letters, 14 bytes
	long := namedPerson{first: "Abdulkadir", last: "Er", city: "Van", noEmail: true}
	f.named(t, short, short, short, long)
	id := readyCampaign(t, f.store, "a brief", segment.Everyone()).ID
	produce(t, f.store, id, content.Texts{SMS: "{{first_name}}", Subject: "k", Body: "m"}, "")
	got := preview(t, f.store, id, now).Samples
	if len(got) != 3 || got[0].SMS != long.first {
		t.Errorf("samples %+v, want %q first", got, long.first)
	}
}
