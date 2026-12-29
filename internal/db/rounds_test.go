package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

var (
	nextQuestions = []db.Asked{{Text: "“sık” için sınır ne olmalı?", Options: []string{"3 sipariş", "5 sipariş"}}}
	nextAnswers   = []db.Answer{{Option: 1}}
)

// twoAnswered is the rounds of a campaign that has answered both.
var twoAnswered = []db.Round{
	{Number: 1, Questions: twoQuestions, Answers: twoAnswers},
	{Number: 2, Questions: nextQuestions, Answers: nextAnswers},
}

// Rows 7 and 10: a second round, and no third one.
func TestAThirdQuestionEndsInRewrite(t *testing.T) {
	ctx := context.Background()
	owner, store := campaigns(t)
	id := asking(t, store)
	answer(t, store, id, 1, twoAnswers)
	ask(t, store, id, 2, nextQuestions)
	open := read(t, store, id)
	if open.State != db.Question {
		t.Errorf("after the second questions: %s", open.State)
	}
	wantRounds(t, "second round open", open.Rounds, twoAnswered[0], db.Round{Number: 2, Questions: nextQuestions})

	// Answers of round 1 while round 2 is open.
	before := everything(t, owner, id)
	if _, started, err := store.AnswerQuestions(ctx, id, 1, []db.Answer{{Option: 1}, {Option: 1}}); !errors.Is(err, db.ErrOtherAnswers) || started {
		t.Errorf("other answers of round 1: started %v, %v", started, err)
	}
	if _, started, err := store.AnswerQuestions(ctx, id, 1, twoAnswers); err != nil || started {
		t.Errorf("the same answers of round 1: started %v, %v", started, err)
	}
	if after := everything(t, owner, id); after != before {
		t.Errorf("round 1 again changed: %s, was %s", after, before)
	}

	claimed := answer(t, store, id, 2, nextAnswers)
	if claimed.Attempt != 3 {
		t.Errorf("attempt %d, want 3", claimed.Attempt)
	}
	wantRounds(t, "claimed", claimed.Rounds, twoAnswered...)

	ask(t, store, id, 3, twoQuestions)
	end := read(t, store, id)
	if end.State != db.Rewrite {
		t.Errorf("after the third questions: %s, want rewrite", end.State)
	}
	wantRounds(t, "rewrite", end.Rounds, twoAnswered...)
	if n := queryInt(t, owner, "SELECT count(*) FROM clarifications"); n != 2 {
		t.Errorf("%d rounds stored, want 2", n)
	}
	before = everything(t, owner, id)
	if _, err := store.ClaimAttempt(ctx, id); !errors.Is(err, db.ErrNotRetryable) {
		t.Errorf("trying a rewrite again: %v", err)
	}
	if _, _, err := store.AnswerQuestions(ctx, id, 3, twoAnswers); !errors.Is(err, db.ErrNoQuestion) {
		t.Errorf("answering a third round: %v", err)
	}
	if after := everything(t, owner, id); after != before {
		t.Errorf("a rewrite changed: %s, was %s", after, before)
	}
}

// Row 9: an open question is not tried again.
func TestAnOpenQuestionCannotBeTriedAgain(t *testing.T) {
	ctx := context.Background()
	owner, store := campaigns(t)
	first := asking(t, store)
	second := asking(t, store)
	answer(t, store, second, 1, twoAnswers)
	ask(t, store, second, 2, nextQuestions)
	for name, id := range map[string]int64{"round 1": first, "round 2": second} {
		before := everything(t, owner, id)
		if _, err := store.ClaimAttempt(ctx, id); !errors.Is(err, db.ErrNotRetryable) {
			t.Errorf("%s open: %v, want ErrNotRetryable", name, err)
		}
		if after := everything(t, owner, id); after != before {
			t.Errorf("%s: changed %s, was %s", name, after, before)
		}
	}
}

// Row 9: a campaign an older installation left with a question and no round.
func TestAQuestionWithoutAStoredRoundCanBeTriedAgain(t *testing.T) {
	ctx := context.Background()
	owner, store := campaigns(t)
	id := create(t, store, "a brief").ID
	put(t, owner, id, db.Question, false)
	c, err := store.ClaimAttempt(ctx, id)
	if err != nil || c.State != db.Preparing || len(c.Rounds) != 0 {
		t.Fatalf("claim: %+v, %v", c, err)
	}
	// Its next questions are round 1.
	ask(t, store, id, 2, twoQuestions)
	wantRounds(t, "after it", read(t, store, id).Rounds, db.Round{Number: 1, Questions: twoQuestions})
}

// Row 9: a retry keeps the answers and counts no round.
func TestARetryKeepsTheRoundsAndCountsNone(t *testing.T) {
	ctx := context.Background()
	owner, store := campaigns(t)
	id := asking(t, store)
	answer(t, store, id, 1, twoAnswers)
	want := twoAnswered[:1]

	// The attempt ends without a result, then one expires, then one fails.
	for name, lose := range map[string]func(attempt int){
		"ended": func(attempt int) {
			if err := store.EndAttempt(ctx, id, attempt); err != nil {
				t.Fatal(err)
			}
		},
		"expired": func(int) {
			exec(t, owner, "UPDATE campaigns SET attempt_ends_at = now() - interval '1 second'")
		},
		"failed": func(attempt int) {
			if err := store.FinishAttempt(ctx, id, attempt, db.Outcome{State: db.Failed}); err != nil {
				t.Fatal(err)
			}
		},
	} {
		lose(read(t, store, id).Attempt)
		c, err := store.ClaimAttempt(ctx, id)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		wantRounds(t, name, c.Rounds, want...)
	}
	// Three retries later the next question is still round 2.
	ask(t, store, id, read(t, store, id).Attempt, nextQuestions)
	c := read(t, store, id)
	if c.State != db.Question {
		t.Errorf("%s, want question", c.State)
	}
	wantRounds(t, "second round", c.Rounds, want[0], db.Round{Number: 2, Questions: nextQuestions})
}

// Row 8: the result of an older attempt, and one that comes twice or too late.
func TestALateResultDoesNotTouchTheAnswers(t *testing.T) {
	ctx := context.Background()
	owner, store := campaigns(t)
	id := asking(t, store)
	answer(t, store, id, 1, twoAnswers)
	refused := func(name string, id int64, attempt int, o db.Outcome) {
		t.Helper()
		before := everything(t, owner, id)
		if err := store.FinishAttempt(ctx, id, attempt, o); !errors.Is(err, db.ErrAttemptOver) {
			t.Errorf("%s: %v, want ErrAttemptOver", name, err)
		}
		if after := everything(t, owner, id); after != before {
			t.Errorf("%s: changed %s, was %s", name, after, before)
		}
	}
	question := db.Outcome{State: db.Question, Questions: nextQuestions}
	refused("questions of the first attempt", id, 1, question)
	refused("a rule of the first attempt", id, 1, db.Outcome{State: db.Ready, Rule: segment.Everyone()})

	again := asking(t, store)
	refused("the same questions twice", again, 1, db.Outcome{State: db.Question, Questions: twoQuestions})

	late := create(t, store, "late").ID
	put(t, owner, late, db.Preparing, true)
	refused("questions after the end", late, 1, question)
}

// Rows 8 and 10: of results at the same time one stores one round.
func TestOneRoundOfManyResultsAtOnce(t *testing.T) {
	owner, _ := campaigns(t)
	store := db.NewStore(many(t, owner))
	for range 20 {
		id := create(t, store, "a brief").ID
		errs := sameMoment(8, func(int) error {
			return store.FinishAttempt(context.Background(), id, 1, db.Outcome{State: db.Question, Questions: twoQuestions})
		})
		stored := 0
		for _, err := range errs {
			switch {
			case err == nil:
				stored++
			case !errors.Is(err, db.ErrAttemptOver):
				t.Errorf("campaign %d: %v", id, err)
			}
		}
		if stored != 1 {
			t.Fatalf("campaign %d: %d results stored, want 1", id, stored)
		}
		wantRounds(t, "stored", read(t, store, id).Rounds, db.Round{Number: 1, Questions: twoQuestions})
		if t.Failed() {
			break
		}
	}
}

// Row 9: a slow database. The row is locked for a second with two answers behind it.
func TestAnswersWaitForALockedRowAndOneIsTaken(t *testing.T) {
	ctx := context.Background()
	owner, store := campaigns(t)
	id := asking(t, store)
	lock, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(ctx)
	if _, err := lock.Exec(ctx, "SELECT 1 FROM campaigns WHERE id = $1 FOR UPDATE", id); err != nil {
		t.Fatal(err)
	}
	type result struct {
		text    string
		started bool
		err     error
	}
	results := make(chan result, 2)
	for _, text := range []string{"first", "second"} {
		go func() {
			_, started, err := store.AnswerQuestions(ctx, id, 1, []db.Answer{{Option: 1}, {Text: text}})
			results <- result{text, started, err}
		}()
	}
	select {
	case r := <-results:
		t.Errorf("answered while the row was locked: %+v", r)
		results <- r
	case <-time.After(time.Second):
	}
	if err := lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var winners []string
	for range 2 {
		switch r := <-results; {
		case r.err == nil && r.started:
			winners = append(winners, r.text)
		case !errors.Is(r.err, db.ErrOtherAnswers) || r.started:
			t.Errorf("%+v", r)
		}
	}
	if len(winners) != 1 {
		t.Fatalf("%q started an attempt, want one", winners)
	}
	c := read(t, store, id)
	if c.Attempt != 2 {
		t.Errorf("attempt %d, want 2", c.Attempt)
	}
	wantRounds(t, "stored", c.Rounds, db.Round{Number: 1, Questions: twoQuestions,
		Answers: []db.Answer{{Option: 1}, {Text: winners[0]}}})
}

// Row 7: a campaign in every other state takes no answers.
func TestNoAnswersInAnyOtherState(t *testing.T) {
	ctx := context.Background()
	owner, store := campaigns(t)
	for _, c := range []struct {
		state db.State
		over  bool
	}{
		{db.Preparing, false}, {db.Preparing, true}, {db.Ready, false}, {db.Unsupported, false},
		{db.NotRecognized, false}, {db.Failed, false}, {db.Rewrite, false},
	} {
		// Once without a round, once with a round that was never answered.
		without := create(t, store, "a brief").ID
		with := asking(t, store)
		for name, id := range map[string]int64{"without a round": without, "with an open round": with} {
			put(t, owner, id, c.state, c.over)
			before := everything(t, owner, id)
			_, started, err := store.AnswerQuestions(ctx, id, 1, twoAnswers)
			if !errors.Is(err, db.ErrNoQuestion) || started || everything(t, owner, id) != before {
				t.Errorf("%s over %v, %s: started %v, %v; want ErrNoQuestion and no change", c.state, c.over, name, started, err)
			}
		}
	}
	f, approvedCampaign := approved(t)
	if _, started, err := f.store.AnswerQuestions(ctx, approvedCampaign, 1, twoAnswers); !errors.Is(err, db.ErrNoQuestion) || started {
		t.Errorf("approved: started %v, %v", started, err)
	}
}
