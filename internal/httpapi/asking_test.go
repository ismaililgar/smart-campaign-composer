package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/db"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
)

// This file is what the tests of questions and answers share.

const (
	vagueBrief = "Alışveriş yapmayanlara ve sık alışveriş yapanlara indirim gönder"

	firstQuestions = `{"questions":[` +
		`{"kind":"meaning","phrase":"Alışveriş yapmayanlara","options":["Son 30 günde sipariş vermeyenler","Sepetten sonra sipariş vermeyenler"]},` +
		`{"kind":"amount","phrase":"sık","options":["En az 3 sipariş","En az 5 sipariş"]}]}`
	// Its phrase is in a typed answer of the first round, not in the brief.
	secondQuestions = `{"questions":[{"kind":"period","phrase":"yeni müşteriler","options":["Son 30 gün","Son 90 gün"]}]}`
	noAudience      = `{"questions":[{"kind":"no_audience","phrase":null,"options":["A","B"]}]}`
	everyoneRule    = `{"everyone":true,"items":[]}`

	meaningText = "“Alışveriş yapmayanlara” ile hangisini kastediyorsunuz?"
	amountText  = "“sık” için sınır ne olmalı?"
	periodText  = "“yeni müşteriler” için hangi zaman aralığı geçerli?"
	audience    = "Mesaj kimlere gitsin?"

	typedByMarketer  = "typed by the marketer"
	chosenByMarketer = "option chosen by the marketer"

	firstAnswers  = `{"round":1,"answers":[{"option":2},{"text":"yalnız yeni müşteriler"}]}`
	secondAnswers = `{"round":2,"answers":[{"option":1}]}`
)

var (
	sentFirst = []sent{
		{meaningText, "Sepetten sonra sipariş vermeyenler", chosenByMarketer},
		{amountText, "yalnız yeni müşteriler", typedByMarketer},
	}
	sentBoth  = append(slices.Clip(sentFirst), sent{periodText, "Son 30 gün", chosenByMarketer})
	shownBoth = []given{
		{meaningText, "Sepetten sonra sipariş vermeyenler", false},
		{amountText, "yalnız yeni müşteriler", true},
		{periodText, "Son 30 gün", false},
	}
)

// sent is one clarification as the LLM gets it.
type sent struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Source   string `json:"source"`
}

type firstMessage struct {
	Brief          string   `json:"brief"`
	Channels       []string `json:"channels"`
	Clarifications []sent   `json:"clarifications"`
}

func messageOf(r llm.Request) (m firstMessage) {
	if len(r.Messages) > 0 {
		_ = json.Unmarshal([]byte(r.Messages[0].Text), &m)
	}
	return m
}

// model records what it gets. Its segment calls are told to segment; its texts
// hold no number and no link.
type model struct {
	segment func(ctx context.Context, m firstMessage) (tool, input string, err error)

	mu               sync.Mutex
	segments, writes []llm.Request
}

func (m *model) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	m.mu.Lock()
	if r.Output != nil {
		m.writes = append(m.writes, r)
		m.mu.Unlock()
		switch channels := messageOf(r).Channels; {
		case slices.Equal(channels, []string{"sms"}):
			return llm.Response{Text: `{"sms":"Merhaba"}`}, nil
		case slices.Equal(channels, []string{"email"}):
			return llm.Response{Text: `{"subject":"Merhaba","body":"Merhaba"}`}, nil
		}
		return llm.Response{Text: textsOf("Merhaba", "Merhaba", "Merhaba")}, nil
	}
	m.segments = append(m.segments, r)
	m.mu.Unlock()
	tool, input, err := m.segment(ctx, messageOf(r))
	if err != nil {
		return llm.Response{}, err
	}
	return calls(tool, input)(ctx, r)
}

func (m *model) seen() (segments, writes []llm.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.segments), slices.Clone(m.writes)
}

func (m *model) asked() int {
	segments, _ := m.seen()
	return len(segments)
}

// twoRounds asks, asks again and then gives the rule for everyone.
func twoRounds() *model {
	return &model{segment: func(_ context.Context, m firstMessage) (string, string, error) {
		switch len(m.Clarifications) {
		case 0:
			return composer.AskClarification, firstQuestions, nil
		case 2:
			return composer.AskClarification, secondQuestions, nil
		}
		return composer.ProposeSegment, everyoneRule, nil
	}}
}

// oneRound asks who is meant and then gives the rule for everyone.
func oneRound() *model {
	return &model{segment: func(_ context.Context, m firstMessage) (string, string, error) {
		if len(m.Clarifications) == 0 {
			return composer.AskClarification, noAudience, nil
		}
		return composer.ProposeSegment, everyoneRule, nil
	}}
}

func modelSite(t *testing.T, m *model) site {
	t.Helper()
	return newSite(t, httpapi.LLM{Client: m})
}

// restarted is another process on the same database, with a store that wrap may
// change.
func (s site) restarted(t *testing.T, m llm.Client, wrap func(*db.Store) httpapi.CampaignStore) site {
	t.Helper()
	config := s.owner.Config()
	config.ConnConfig.RuntimeParams["role"] = "campaign_app"
	app, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	store := db.NewStore(app)
	var used httpapi.CampaignStore = store
	if wrap != nil {
		used = wrap(store)
	}
	jobs := httpapi.NewCampaigns(used, httpapi.LLM{Client: m})
	t.Cleanup(jobs.Stop)
	return site{s.owner, httpapi.New(store, static, jobs.Routes), jobs}
}

type questions struct {
	Round int `json:"round"`
	Items []struct {
		Text    string   `json:"text"`
		Options []string `json:"options"`
	} `json:"items"`
}

func (q *questions) texts() (texts []string) {
	if q != nil {
		for _, item := range q.Items {
			texts = append(texts, item.Text)
		}
	}
	return texts
}

type given struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Typed    bool   `json:"typed"`
}

type setting struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	Default bool   `json:"default"`
}

type asked struct {
	campaign
	Questions *questions `json:"questions"`
	Answered  []given    `json:"answered"`
	Settings  []setting  `json:"settings"`
}

func (s site) view(t *testing.T, id int64) (v asked) {
	t.Helper()
	s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", id), "", 200, &v)
	return v
}

// reaches waits until the campaign has left preparing, and fails unless it is in
// state then.
func (s site) reaches(t *testing.T, id int64, state string) asked {
	t.Helper()
	s.settled(t, id)
	v := s.view(t, id)
	if v.State != state {
		t.Fatalf("campaign %d: %s %q, want %s", id, v.State, v.Message, state)
	}
	return v
}

// open is a new campaign with its question open.
func open(t *testing.T, s site) int64 {
	t.Helper()
	id := s.post(t, "a brief")
	s.reaches(t, id, "question")
	return id
}

func answersPath(id int64) string { return fmt.Sprintf("/api/campaigns/%d/answers", id) }

// answerWith sends body and fails unless the answer is want with the id.
func (s site) answerWith(t *testing.T, id int64, body string, want int) {
	t.Helper()
	got := s.send(t, "POST", answersPath(id), body, want, nil)
	if got != fmt.Sprintf("{\"id\":%d}\n", id) {
		t.Errorf("answered %q, want the id", got)
	}
}

func (s site) refuseAnswers(t *testing.T, what string, id int64, body string, want int) {
	t.Helper()
	refusal(t, what, s.request("POST", answersPath(id), body, nil), want)
}

// snapshot is the campaign and every round as they are in the database.
func (s site) snapshot(t *testing.T, id int64) string {
	t.Helper()
	var rounds string
	err := s.owner.QueryRow(context.Background(),
		"SELECT coalesce(string_agg(to_jsonb(q)::text, ';' ORDER BY to_jsonb(q)::text), '') FROM clarifications q").Scan(&rounds)
	if err != nil {
		t.Fatalf("read the rounds: %v", err)
	}
	return s.row(t, id) + rounds
}
