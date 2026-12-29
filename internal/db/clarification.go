package db

import (
	"context"
	"errors"
)

// Rewrite: the brief was still unclear after the last round of answers.
const Rewrite State = "rewrite"

// MaxRounds is the number of times a marketer is asked about one brief.
const MaxRounds = 2

// Asked is a question as it was shown.
type Asked struct {
	Text    string
	Options []string
}

// Answer answers one question: with the option of that number, counted from 1,
// or, if Option is 0, with Text.
type Answer struct {
	Option int
	Text   string
}

// Round is the questions of one attempt. Answers is empty until they are given.
type Round struct {
	Number    int // from 1
	Questions []Asked
	Answers   []Answer
}

// Stated is what the brief says about the texts itself; the rest are defaults.
type Stated struct {
	Channels bool
	Turkish  bool
	Tone     string // the words of the brief
}

var (
	// ErrNoQuestion: the campaign has no such round of questions open.
	ErrNoQuestion = errors.New("no such question is open")
	// ErrOtherAnswers: the round was answered with something else.
	ErrOtherAnswers = errors.New("the questions have other answers")
	// ErrBadAnswers: the answers do not fit the questions.
	ErrBadAnswers = errors.New("the answers do not fit the questions")
)

// AnswerQuestions stores the answers of a round and starts the next attempt. The
// same answers again start nothing: started is then false.
func (s *Store) AnswerQuestions(ctx context.Context, id int64, round int, answers []Answer) (c Campaign, started bool, err error) {
	return Campaign{}, false, errors.New("not built")
}
