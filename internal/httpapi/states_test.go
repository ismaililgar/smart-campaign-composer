package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"campaign-composer/internal/llm"
)

// Rows 6, 9 and 10: the stored answers are shown in every state, and no question
// is open once they are given.
func TestTheAnswersAreShownInEveryState(t *testing.T) {
	s := modelSite(t, oneRound())
	id := open(t, s)
	s.answerWith(t, id, bodyOfA, 202)
	s.reaches(t, id, "ready")
	s.content(t, id, "ready", "failed")
	s.jobs.Stop()
	for _, c := range []struct {
		state, ends, want string
		canRetry          bool
	}{
		{"preparing", "1", "preparing", false},
		{"preparing", "-1", "interrupted", true},
		{"ready", "1", "ready", false},
		{"unsupported", "1", "unsupported", true},
		{"not_recognized", "1", "not_recognized", true},
		{"failed", "1", "failed", true},
		{"rewrite", "1", "rewrite", false},
	} {
		s.exec(t, `UPDATE campaigns SET state = $1::text, attempt_ends_at = now() + make_interval(hours => $2::int),
			rule = CASE WHEN $1::text = 'ready' THEN '{"version":1,"everyone":true}'::jsonb END, message = '' WHERE id = $3`,
			c.state, c.ends, id)
		v := s.view(t, id)
		body := s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", id), "", 200, nil)
		if v.State != c.want || v.CanRetry != c.canRetry || !reflect.DeepEqual(v.Answered, []given{{audience, "A", false}}) ||
			strings.Contains(body, `"questions"`) || strings.Contains(body, `"settings"`) != (c.want == "ready") {
			t.Errorf("%s: %s", c.want, body)
		}
	}
}

// Row 9: a question as an older installation left it.
func TestAQuestionWithoutARoundCanBeTriedAgain(t *testing.T) {
	s := modelSite(t, oneRound())
	var id int64
	err := s.owner.QueryRow(context.Background(), `INSERT INTO campaigns (brief, state, message)
		VALUES ('a brief', 'question', 'Hangisi?') RETURNING id`).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	v := s.view(t, id)
	if v.State != "question" || !v.CanRetry || v.Questions != nil || v.Answered != nil || v.Message != "" {
		t.Errorf("got %+v", v)
	}
	s.refuseAnswers(t, "no round", id, bodyOfA, 409)
	s.send(t, "POST", fmt.Sprintf("/api/campaigns/%d/segment", id), "", 202, nil)
	if v := s.reaches(t, id, "question"); v.Questions == nil || v.Questions.Round != 1 || v.CanRetry {
		t.Errorf("tried again: %+v", v)
	}
}

// Rows 1 and 21: what the screen says about a brief that was not understood.
func TestANotRecognizedBriefNamesTheWord(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		want string
	}{
		"with a word":    {llm.NotRecognized{Word: "hariç"}, "Mock LLM “hariç” sözcüğünü anlayamadı."},
		"without a word": {llm.ErrNotRecognized, "Mock LLM bu brief'i anlayamadı."},
		"an empty word":  {llm.NotRecognized{}, "Mock LLM bu brief'i anlayamadı."},
	} {
		t.Run(name, func(t *testing.T) {
			s := modelSite(t, &model{segment: func(context.Context, firstMessage) (string, string, error) {
				return "", "", c.err
			}})
			id := s.post(t, "VIP'ler hariç herkese gönder")
			v := s.reaches(t, id, "not_recognized")
			if v.Message != c.want || !v.CanRetry || v.Questions != nil {
				t.Errorf("got %+v", v)
			}
			var list struct{ Campaigns []json.RawMessage }
			s.send(t, "GET", "/api/campaigns", "", 200, &list)
			var listed campaign
			if err := json.Unmarshal(list.Campaigns[0], &listed); err != nil || listed.Message != c.want {
				t.Errorf("list: %s", list.Campaigns[0])
			}
		})
	}
}
