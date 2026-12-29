package httpapi_test

import (
	"context"
	"encoding/json"
	"slices"
	"sync/atomic"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
)

// Row 54: SQL written as text stays text.

var statements = []string{
	`'); DROP TABLE campaigns; --`,
	`' OR '1'='1`,
	`\'; TRUNCATE people CASCADE; --`,
	`$$; DELETE FROM people; $$`,
	`"; UPDATE people SET sms_permission = true; --`,
}

// untouched fails unless the people and the tables are as they were.
func (s site) untouched(t *testing.T, campaigns int) {
	t.Helper()
	var people, permitted, stored int
	err := s.owner.QueryRow(context.Background(), `SELECT count(*), count(*) FILTER (WHERE sms_permission),
		(SELECT count(*) FROM campaigns) FROM people`).Scan(&people, &permitted, &stored)
	if err != nil || people != 2 || permitted != 1 || stored != campaigns {
		t.Errorf("%d people, %d with SMS permission, %d campaigns, %v; want 2, 1, %d", people, permitted, stored, err, campaigns)
	}
}

func withPeople(t *testing.T, model httpapi.LLM) site {
	t.Helper()
	s := newSite(t, model)
	s.exec(t, `INSERT INTO people VALUES
		(1, 'Ada', 'Er', 'İzmir', 'a@x.example', '+900000000001', true, false, '2025-01-01'),
		(2, 'Can', 'Er', 'Van', 'b@x.example', '+900000000002', false, true, '2025-01-01')`)
	return s
}

// shownAsWritten checks a stored field, in the database and in both answers.
func (s site) shownAsWritten(t *testing.T, id int64, column, text string) {
	t.Helper()
	var stored string
	err := s.owner.QueryRow(context.Background(), "SELECT "+column+" FROM campaigns WHERE id = $1", id).Scan(&stored)
	if err != nil || stored != text {
		t.Errorf("stored %q, %v; want %q", stored, err, text)
	}
	shown := s.get(t, id)
	var list struct{ Campaigns []campaign }
	s.send(t, "GET", "/api/campaigns", "", 200, &list)
	got := []string{shown.Brief}
	if column == "message" {
		got = []string{shown.Message}
	}
	for _, c := range list.Campaigns {
		if c.ID == id && column == "brief" {
			got = append(got, c.Brief)
		}
	}
	for _, g := range got {
		if g != text {
			t.Errorf("shown %q, want %q", g, text)
		}
	}
}

func TestSQLInABriefStaysText(t *testing.T) {
	s := withPeople(t, httpapi.LLM{Client: mockllm.New()})
	for i, text := range statements {
		id := s.post(t, text)
		if c := s.settled(t, id); c.State != "not_recognized" {
			t.Errorf("%q: %+v", text, c)
		}
		s.shownAsWritten(t, id, "brief", text)
		s.untouched(t, i+1)
	}
}

// The phrase is quoted from the brief, so the brief is the hostile text too.
func TestSQLInAReasonStaysText(t *testing.T) {
	for _, text := range statements {
		input, err := json.Marshal(map[string]string{"phrase": text})
		if err != nil {
			t.Fatal(err)
		}
		s := withPeople(t, httpapi.LLM{Client: calls(composer.ReportUnsupported, string(input))})
		id := s.post(t, text)
		if c := s.settled(t, id); c.State != "unsupported" {
			t.Errorf("%q: %+v", text, c)
		}
		s.shownAsWritten(t, id, "message", "“"+text+"” desteklenmiyor.")
		s.untouched(t, 1)
	}
}

func TestSQLInAQuestionAndItsAnswersStaysText(t *testing.T) {
	for _, text := range statements {
		input, err := json.Marshal(map[string]any{"questions": []any{
			map[string]any{"kind": "meaning", "phrase": text, "options": []string{text, "B"}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		s := withPeople(t, httpapi.LLM{Client: calls(composer.AskClarification, string(input))})
		id := s.post(t, text)
		v := s.reaches(t, id, "question")
		question := "“" + text + "” ile hangisini kastediyorsunuz?"
		if q := v.Questions; q == nil || len(q.Items) != 1 || q.Items[0].Text != question || q.Items[0].Options[0] != text {
			t.Fatalf("%q: questions %+v", text, v.Questions)
		}
		s.answerWith(t, id, `{"round":1,"answers":[{"option":1}]}`, 202)
		s.reaches(t, id, "question")
		s.answerWith(t, id, `{"round":2,"answers":[{"text":`+jsonString(text)+`}]}`, 202)
		v = s.reaches(t, id, "rewrite")
		want := []given{{question, text, false}, {question, text, true}}
		if !slices.Equal(v.Answered, want) || v.Brief != text {
			t.Errorf("%q: %+v", text, v)
		}
		s.untouched(t, 1)
	}
}

func TestSQLAsACityOfTheLLMIsRefused(t *testing.T) {
	for _, text := range append([]string{`İzmir' OR '1'='1`, `İzmir'); DELETE FROM people; --`}, statements...) {
		city, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		var asked atomic.Int32
		propose := calls(composer.ProposeSegment, `{"everyone":false,"items":[{"id":"g","parent":null,"connective":"and"},`+
			`{"id":"c","parent":"g","field":"city","operator":"in","cities":[`+string(city)+`]}]}`)
		s := withPeople(t, httpapi.LLM{Client: client(func(ctx context.Context, r llm.Request) (llm.Response, error) {
			asked.Add(1)
			return propose(ctx, r)
		})})
		id := s.post(t, "a brief")
		c := s.settled(t, id)
		var noRule bool
		err = s.owner.QueryRow(context.Background(), "SELECT rule IS NULL FROM campaigns WHERE id = $1", id).Scan(&noRule)
		if err != nil || !noRule || c.State != "failed" || c.Conditions != nil || asked.Load() != 5 {
			t.Errorf("%q: %+v, rule stored %v, the LLM asked %d times, %v", text, c, !noRule, asked.Load(), err)
		}
		s.untouched(t, 1)
	}
}
