package db_test

import (
	"context"
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// Rows 16 to 18: what the brief states is stored with the rule, the rest is a
// default.
func TestWhatTheBriefStatesIsStoredWithTheRule(t *testing.T) {
	ctx := context.Background()
	_, store := campaigns(t)
	sms, email := content.Channels{SMS: true}, content.Channels{Email: true}
	both := content.Channels{SMS: true, Email: true}
	for name, c := range map[string]struct {
		outcome db.Outcome
		on      content.Channels
		stated  db.Stated
	}{
		"nothing":     {db.Outcome{}, both, db.Stated{}},
		"sms only":    {db.Outcome{Channels: &sms}, sms, db.Stated{Channels: true}},
		"email only":  {db.Outcome{Channels: &email}, email, db.Stated{Channels: true}},
		"both":        {db.Outcome{Channels: &both}, both, db.Stated{Channels: true}},
		"turkish":     {db.Outcome{Turkish: true}, both, db.Stated{Turkish: true}},
		"a tone":      {db.Outcome{Tone: `samimi ama "kısa" 'ğ'`}, both, db.Stated{Tone: `samimi ama "kısa" 'ğ'`}},
		"all of them": {db.Outcome{Channels: &sms, Turkish: true, Tone: "resmi"}, sms, db.Stated{Channels: true, Turkish: true, Tone: "resmi"}},
		"SQL in tone": {db.Outcome{Tone: `'); DROP TABLE campaigns; --`}, both, db.Stated{Tone: `'); DROP TABLE campaigns; --`}},
	} {
		created := create(t, store, "a brief")
		o := c.outcome
		o.State, o.Rule = db.Ready, segment.Everyone()
		if err := store.FinishAttempt(ctx, created.ID, 1, o); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := read(t, store, created.ID)
		if got.Channels != c.on || got.Stated != c.stated {
			t.Errorf("%s: channels %+v, stated %+v; want %+v, %+v", name, got.Channels, got.Stated, c.on, c.stated)
		}
		claimed, err := store.ClaimContent(ctx, created.ID, got.Version)
		if err != nil || claimed.Channels != c.on || claimed.Stated != c.stated {
			t.Errorf("%s, claimed for content: channels %+v, stated %+v, %v", name, claimed.Channels, claimed.Stated, err)
		}
	}
}

// Row 14: the content is produced with the answers.
func TestAClaimOfTheContentHasTheRounds(t *testing.T) {
	ctx := context.Background()
	_, store := campaigns(t)
	id := asking(t, store)
	answer(t, store, id, 1, twoAnswers)
	if err := store.FinishAttempt(ctx, id, 2, db.Outcome{State: db.Ready, Rule: segment.Everyone()}); err != nil {
		t.Fatal(err)
	}
	c := read(t, store, id)
	claimed, err := store.ClaimContent(ctx, id, c.Version)
	if err != nil {
		t.Fatal(err)
	}
	want := db.Round{Number: 1, Questions: twoQuestions, Answers: twoAnswers}
	wantRounds(t, "claimed for content", claimed.Rounds, want)
	wantRounds(t, "read", c.Rounds, want)
}
