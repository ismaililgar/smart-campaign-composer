package db_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// twoQuestions is a round as the backend stores it.
var twoQuestions = []db.Asked{
	{Text: "“alışveriş yapmayan” ile hangisini kastediyorsunuz?", Options: []string{"Son 30 günde", "Sepetten sonra"}},
	{Text: "Mesaj kimlere gitsin?", Options: []string{"Herkese", "İzmir'e", "Van'a"}},
}

var twoAnswers = []db.Answer{{Option: 2}, {Text: "yalnız İzmir"}}

// ask ends the running attempt of a campaign with questions.
func ask(t *testing.T, store *db.Store, id int64, attempt int, questions []db.Asked) {
	t.Helper()
	err := store.FinishAttempt(context.Background(), id, attempt, db.Outcome{State: db.Question, Questions: questions})
	if err != nil {
		t.Fatalf("store the questions: %v", err)
	}
}

// asking is a new campaign with its first round open.
func asking(t *testing.T, store *db.Store) int64 {
	t.Helper()
	id := create(t, store, "a brief").ID
	ask(t, store, id, 1, twoQuestions)
	return id
}

func read(t *testing.T, store *db.Store, id int64) db.Campaign {
	t.Helper()
	c, err := store.Campaign(context.Background(), id)
	if err != nil {
		t.Fatalf("read campaign %d: %v", id, err)
	}
	return c
}

func answer(t *testing.T, store *db.Store, id int64, round int, answers []db.Answer) db.Campaign {
	t.Helper()
	c, started, err := store.AnswerQuestions(context.Background(), id, round, answers)
	if err != nil || !started {
		t.Fatalf("answer round %d of campaign %d: started %v, %v", round, id, started, err)
	}
	return c
}

// everything is a campaign and its rounds as stored.
func everything(t *testing.T, owner *pgxpool.Pool, id int64) string {
	t.Helper()
	var rounds *string
	err := owner.QueryRow(context.Background(), `SELECT string_agg(to_jsonb(q)::text, ';' ORDER BY to_jsonb(q)::text)
		FROM clarifications q`).Scan(&rounds)
	if err != nil {
		t.Fatalf("read the rounds: %v", err)
	}
	s := row(t, owner, id)
	if rounds != nil {
		s += *rounds
	}
	return s
}

func wantRounds(t *testing.T, what string, got []db.Round, want ...db.Round) {
	t.Helper()
	same := len(got) == len(want)
	for i := 0; same && i < len(want); i++ {
		same = got[i].Number == want[i].Number && reflect.DeepEqual(got[i].Questions, want[i].Questions) &&
			len(got[i].Answers) == len(want[i].Answers) &&
			(len(want[i].Answers) == 0 || reflect.DeepEqual(got[i].Answers, want[i].Answers))
	}
	if !same {
		t.Errorf("%s: rounds %+v, want %+v", what, got, want)
	}
}

// Rows 4 and 9: a round is stored open, and its answers start the next attempt.
func TestAnswersAreStoredAndStartTheNextAttempt(t *testing.T) {
	owner, store := campaigns(t)
	id := asking(t, store)
	open := read(t, store, id)
	if open.State != db.Question || open.Attempt != 1 {
		t.Errorf("after the questions: %+v", open)
	}
	wantRounds(t, "open", open.Rounds, db.Round{Number: 1, Questions: twoQuestions})

	claimed := answer(t, store, id, 1, twoAnswers)
	answered := db.Round{Number: 1, Questions: twoQuestions, Answers: twoAnswers}
	if claimed.ID != id || claimed.Brief != "a brief" || claimed.State != db.Preparing || claimed.Attempt != 2 ||
		claimed.Interrupted || claimed.Message != "" {
		t.Errorf("claimed %+v", claimed)
	}
	wantRounds(t, "returned", claimed.Rounds, answered)
	wantRounds(t, "read", read(t, store, id).Rounds, answered)
	var seconds float64
	err := owner.QueryRow(context.Background(),
		"SELECT extract(epoch FROM attempt_ends_at - now()) FROM campaigns WHERE id = $1", id).Scan(&seconds)
	if err != nil || seconds <= 60 || seconds > 70 {
		t.Errorf("the attempt ends in %v s, %v; want 70 s", seconds, err)
	}
}

// Row 4: answers that do not fit the questions, and rounds that are not there.
func TestAnswersThatDoNotFitAreRefused(t *testing.T) {
	ctx := context.Background()
	owner, store := campaigns(t)
	id := asking(t, store)
	before := everything(t, owner, id)
	refused := func(name string, id int64, round int, answers []db.Answer, want error) {
		t.Helper()
		_, started, err := store.AnswerQuestions(ctx, id, round, answers)
		if !errors.Is(err, want) || started {
			t.Errorf("%s: started %v, %v; want %v", name, started, err, want)
		}
	}
	one, two := db.Answer{Option: 1}, db.Answer{Option: 2}
	for name, answers := range map[string][]db.Answer{
		"none":                    nil,
		"one too few":             {one},
		"one too many":            {one, two, one},
		"option past the first":   {{Option: 3}, two},
		"option past the second":  {one, {Option: 4}},
		"a negative option":       {{Option: -1}, two},
		"option and text":         {{Option: 1, Text: "x"}, two},
		"neither option nor text": {{}, two},
	} {
		refused(name, id, 1, answers, db.ErrBadAnswers)
	}
	for _, round := range []int{-1, 0, 2, 3} {
		refused("another round", id, round, twoAnswers, db.ErrNoQuestion)
	}
	refused("an unknown campaign", id+100, 1, twoAnswers, db.ErrNoCampaign)
	refused("a campaign without questions", create(t, store, "b").ID, 1, twoAnswers, db.ErrNoQuestion)
	if after := everything(t, owner, id); after != before {
		t.Errorf("a refusal changed: %s, was %s", after, before)
	}
	answer(t, store, id, 1, []db.Answer{{Option: 2}, {Option: 3}})
}

// Rows 5 and 6: the same answers again start nothing, others are refused.
func TestAnAnsweredRoundKeepsItsAnswers(t *testing.T) {
	ctx := context.Background()
	owner, store := campaigns(t)
	id := asking(t, store)
	answer(t, store, id, 1, twoAnswers)

	again := func(when string) {
		t.Helper()
		before := everything(t, owner, id)
		c, started, err := store.AnswerQuestions(ctx, id, 1, twoAnswers)
		if err != nil || started || c.ID != id {
			t.Errorf("%s, the same again: %+v, started %v, %v", when, c, started, err)
		}
		wantRounds(t, when, c.Rounds[:min(1, len(c.Rounds))], db.Round{Number: 1, Questions: twoQuestions, Answers: twoAnswers})
		for name, other := range map[string][]db.Answer{
			"another option":         {{Option: 1}, twoAnswers[1]},
			"another text":           {twoAnswers[0], {Text: "yalnız izmir"}},
			"the option as a text":   {{Text: "Sepetten sonra"}, twoAnswers[1]},
			"in another order":       {twoAnswers[1], twoAnswers[0]},
			"a text with one more ":  {twoAnswers[0], {Text: "yalnız İzmir "}},
			"the text as the option": {twoAnswers[0], {Option: 2}},
		} {
			if _, started, err := store.AnswerQuestions(ctx, id, 1, other); !errors.Is(err, db.ErrOtherAnswers) || started {
				t.Errorf("%s, %s: started %v, %v; want ErrOtherAnswers", when, name, started, err)
			}
		}
		if after := everything(t, owner, id); after != before {
			t.Errorf("%s: changed %s, was %s", when, after, before)
		}
	}
	again("while preparing")
	ready := db.Outcome{State: db.Ready, Rule: segment.Everyone()}
	if err := store.FinishAttempt(ctx, id, 2, ready); err != nil {
		t.Fatal(err)
	}
	again("when ready")
}

// Row 4: what was typed comes back letter for letter.
func TestAHostileAnswerComesBackLetterForLetter(t *testing.T) {
	owner, store := campaigns(t)
	questions := []db.Asked{{Text: `“'); DROP TABLE campaigns; --” için sınır ne olmalı?`,
		Options: []string{`' OR '1'='1`, `$$; DELETE FROM people; $$`}}}
	for _, text := range []string{
		`'); DROP TABLE clarifications; --`, `"; UPDATE campaigns SET approved_at = now(); --`,
		`\'; \\ \u0000 %s $1 ?`, "{\"option\":1}", "satır\nsatır\r\n\t son ", "ğüşıİöç 🎉 é “x” <b>&amp;</b> \u2028",
	} {
		id := create(t, store, "a brief").ID
		ask(t, store, id, 1, questions)
		want := []db.Answer{{Text: text}}
		answer(t, store, id, 1, want)
		wantRounds(t, text, read(t, store, id).Rounds, db.Round{Number: 1, Questions: questions, Answers: want})
	}
	if n := queryInt(t, owner, "SELECT count(*) FROM campaigns WHERE approved_at IS NULL"); n != 6 {
		t.Errorf("%d campaigns, want 6", n)
	}
}

// Row 13: rounds of one campaign never appear in another.
func TestEveryCampaignReadsItsOwnRounds(t *testing.T) {
	ctx := context.Background()
	_, store := campaigns(t)
	questions := func(name string) []db.Asked {
		return []db.Asked{{Text: name + "?", Options: []string{name + " 1", name + " 2"}}}
	}
	first, second, none := create(t, store, "a").ID, create(t, store, "a").ID, create(t, store, "a").ID
	ask(t, store, first, 1, questions("first"))
	ask(t, store, second, 1, questions("second"))
	answer(t, store, second, 1, []db.Answer{{Text: "of the second"}})
	answer(t, store, first, 1, []db.Answer{{Text: "of the first"}})
	for id, name := range map[int64]string{first: "first", second: "second"} {
		wantRounds(t, name, read(t, store, id).Rounds,
			db.Round{Number: 1, Questions: questions(name), Answers: []db.Answer{{Text: "of the " + name}}})
	}
	if err := store.FinishAttempt(ctx, none, 1, db.Outcome{State: db.Failed}); err != nil {
		t.Fatal(err)
	}
	c, err := store.ClaimAttempt(ctx, none)
	if err != nil || len(c.Rounds) != 0 || len(read(t, store, none).Rounds) != 0 {
		t.Errorf("a campaign without questions: %+v, %v", c.Rounds, err)
	}
}
