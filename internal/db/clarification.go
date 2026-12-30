package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// Rewrite: the brief was still unclear after the last round of answers.
const Rewrite State = "rewrite"

// MaxRounds is the number of times a marketer is asked about one brief.
const MaxRounds = 2

// Asked is a question as it was shown.
type Asked struct {
	Text    string   `json:"text"`
	Options []string `json:"options"`
}

// Answer answers one question: with the option of that number, counted from 1,
// or, if Option is 0, with Text.
type Answer struct {
	Option int    `json:"option"`
	Text   string `json:"text"`
}

// Round is the questions of one attempt. Answers is empty until they are given.
type Round struct {
	Number    int      `json:"number"` // from 1
	Questions []Asked  `json:"questions"`
	Answers   []Answer `json:"answers"`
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

// roundsColumn is the rounds of the campaign it is selected with: read in one
// statement, they are those of the state that is read.
const roundsColumn = `(SELECT jsonb_agg(jsonb_build_object(
		'number', q.round, 'questions', q.questions, 'answers', q.answers) ORDER BY q.round)
	FROM clarifications q WHERE q.campaign_id = campaigns.id)`

// answerRound stores the answers of the open round and claims the attempt that
// uses them, in one statement: of answers at the same time one is taken.
const answerRound = `WITH given AS (
		UPDATE clarifications SET answers = $3, answered_at = now()
		WHERE campaign_id = $1 AND round = $2 AND answers IS NULL
			AND EXISTS (SELECT FROM campaigns WHERE id = $1 AND state = 'question')
		RETURNING campaign_id)
	UPDATE campaigns SET state = 'preparing', message = '', unanswered = false, attempt = attempt + 1,
		attempt_ends_at = steady_now() + interval '70 seconds'
	WHERE id IN (SELECT campaign_id FROM given) AND state = 'question'
	RETURNING `

// AnswerQuestions stores the answers of a round and starts the next attempt. The
// same answers again start nothing: started is then false.
func (s *Store) AnswerQuestions(ctx context.Context, id int64, round int, answers []Answer) (c Campaign, started bool, err error) {
	// The questions never change, so the answers may be checked before the write.
	c, open, err := s.CheckAnswers(ctx, id, round, answers)
	if err != nil || !open {
		return c, false, err
	}
	encoded, err := json.Marshal(answers)
	if err != nil {
		return Campaign{}, false, fmt.Errorf("answer campaign %d: %w", id, err)
	}
	claimed, err := scanCampaign(s.pool.QueryRow(ctx, answerRound+campaignColumns, id, round, encoded))
	switch {
	case err == nil:
		// The statement does not see its own answers. Earlier rounds are final.
		claimed.Rounds = c.Rounds
		claimed.Rounds[len(claimed.Rounds)-1].Answers = answers
		return claimed, true, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return Campaign{}, false, fmt.Errorf("answer campaign %d: %w", id, err)
	}
	// Other answers came first.
	c, open, err = s.CheckAnswers(ctx, id, round, answers)
	if err == nil && open {
		err = ErrNoQuestion
	}
	return c, false, err
}

// CheckAnswers reads the campaign and says whether round waits for these
// answers, storing nothing. If it has them already, open is false without an
// error.
func (s *Store) CheckAnswers(ctx context.Context, id int64, round int, answers []Answer) (c Campaign, open bool, err error) {
	c, err = scanCampaign(s.pool.QueryRow(ctx, "SELECT "+campaignColumns+" FROM campaigns WHERE id = $1", id))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Campaign{}, false, ErrNoCampaign
	case err != nil:
		return Campaign{}, false, fmt.Errorf("read campaign %d: %w", id, err)
	}
	i := slices.IndexFunc(c.Rounds, func(r Round) bool { return r.Number == round })
	if i < 0 {
		return Campaign{}, false, ErrNoQuestion
	}
	asked := c.Rounds[i]
	if !fits(answers, asked.Questions) {
		return Campaign{}, false, ErrBadAnswers
	}
	switch {
	case asked.Answers != nil && slices.Equal(asked.Answers, answers):
		return c, false, nil
	case asked.Answers != nil:
		return Campaign{}, false, ErrOtherAnswers
	case c.State != Question:
		return Campaign{}, false, ErrNoQuestion
	}
	return c, true, nil
}

// fits reports whether there is one answer for each question, each with an
// option that exists or with a text.
func fits(answers []Answer, questions []Asked) bool {
	if len(answers) != len(questions) {
		return false
	}
	for i, a := range answers {
		if a.Option < 0 || a.Option > len(questions[i].Options) || (a.Option == 0) == (a.Text == "") {
			return false
		}
	}
	return true
}

// ask ends an attempt with questions. They become the next round, unless the
// marketer has been asked MaxRounds times: then the brief has to be rewritten.
func (s *Store) ask(ctx context.Context, id int64, attempt int, questions []Asked) error {
	encoded, err := json.Marshal(questions)
	if err != nil {
		return fmt.Errorf("finish campaign %d: %w", id, err)
	}
	var taken int
	err = s.pool.QueryRow(ctx, `WITH asked AS (
			SELECT count(*) AS rounds FROM clarifications WHERE campaign_id = $1),
		done AS (
			UPDATE campaigns SET state = CASE WHEN asked.rounds < $3 THEN 'question' ELSE 'rewrite' END,
				rule = NULL, message = '', unanswered = asked.rounds < $3
			FROM asked
			WHERE id = $1 AND attempt = $2 AND state = 'preparing' AND attempt_ends_at > steady_now()
			RETURNING id, state, asked.rounds),
		added AS (
			INSERT INTO clarifications (campaign_id, round, questions)
			SELECT id, rounds + 1, $4 FROM done WHERE state = 'question')
		SELECT count(*) FROM done`, id, attempt, MaxRounds, encoded).Scan(&taken)
	switch {
	case err != nil:
		return fmt.Errorf("finish campaign %d: %w", id, err)
	case taken == 0:
		return ErrAttemptOver
	}
	return nil
}
