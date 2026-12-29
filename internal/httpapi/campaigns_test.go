package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
)

// client is an LLM made of a function.
type client func(context.Context, llm.Request) (llm.Response, error)

func (f client) Respond(ctx context.Context, r llm.Request) (llm.Response, error) { return f(ctx, r) }

// calls answers every request with one call.
func calls(tool, input string) client {
	return func(context.Context, llm.Request) (llm.Response, error) {
		return llm.Response{Calls: []llm.ToolCall{{ID: "1", Name: tool, Input: json.RawMessage(input)}}}, nil
	}
}

type site struct {
	owner   *pgxpool.Pool
	handler http.Handler
	jobs    *httpapi.Campaigns
}

// newSite returns the API on an empty database, with the rights of the app.
func newSite(t *testing.T, model httpapi.LLM) site {
	t.Helper()
	ctx := context.Background()
	owner := dbtest.New(t)
	if err := db.Migrate(ctx, owner); err != nil {
		t.Fatal(err)
	}
	config := owner.Config()
	config.ConnConfig.RuntimeParams["role"] = "campaign_app"
	app, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	store := db.NewStore(app)
	jobs := httpapi.NewCampaigns(store, model)
	t.Cleanup(jobs.Stop)
	return site{owner, httpapi.New(store, static, jobs.Routes), jobs}
}

func (s site) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := s.owner.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// send sends a request and decodes the answer into into, if the status is want.
func (s site) send(t *testing.T, method, path, body string, want int, into any) string {
	t.Helper()
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	if rec.Code != want {
		t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, rec.Body, want)
	}
	if into != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			t.Fatalf("%s %s: %q: %v", method, path, rec.Body, err)
		}
	}
	return rec.Body.String()
}

type conditions struct {
	Text     string       `json:"text"`
	Children []conditions `json:"children"`
}

type campaign struct {
	ID         int64       `json:"id"`
	Brief      string      `json:"brief"`
	State      string      `json:"state"`
	StateText  string      `json:"state_text"`
	Message    string      `json:"message"`
	CanRetry   bool        `json:"can_retry"`
	CreatedAt  time.Time   `json:"created_at"`
	Conditions *conditions `json:"conditions"`
}

func (s site) get(t *testing.T, id int64) campaign {
	t.Helper()
	var c campaign
	s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", id), "", 200, &c)
	return c
}

func (s site) post(t *testing.T, brief string) int64 {
	t.Helper()
	body, err := json.Marshal(map[string]string{"brief": brief})
	if err != nil {
		t.Fatal(err)
	}
	var created struct{ ID int64 }
	s.send(t, "POST", "/api/campaigns", string(body), 201, &created)
	return created.ID
}

// settled waits until the campaign is no longer being prepared.
func (s site) settled(t *testing.T, id int64) campaign {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		c := s.get(t, id)
		if c.State != "preparing" {
			return c
		}
		if time.Now().After(deadline) {
			t.Fatalf("campaign %d is still being prepared", id)
		}
	}
}

// Test 30: what each answer of the LLM makes of a campaign.
func TestEveryOutcomeOfAPreparation(t *testing.T) {
	const caseBrief = "Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder."
	for name, c := range map[string]struct {
		model                     llm.Client
		brief                     string
		state, text, message      string
		canRetry, showsConditions bool
	}{
		"a rule": {mockllm.New(), "Herkese indirim gönder", "ready", "Hazır", "", false, true},
		"a question": {mockllm.New(), caseBrief, "question", "Soru var",
			"", false, false},
		"unsupported": {calls(composer.ReportUnsupported, `{"phrase":"kadınlar"}`), "kadınlar",
			"unsupported", "Desteklenmiyor", "“kadınlar” desteklenmiyor.", true, false},
		"not recognized": {mockllm.New(), "merhaba", "not_recognized", "Anlaşılamadı",
			"Mock LLM bu brief'i anlayamadı.", true, false},
		"an error": {client(func(context.Context, llm.Request) (llm.Response, error) {
			return llm.Response{}, errors.New("api key sk-secret refused")
		}), "a brief", "failed", "Hazırlanamadı", "Segment hazırlanamadı.", true, false},
		"no valid rule": {calls(composer.ProposeSegment, `{}`), "a brief", "failed", "Hazırlanamadı",
			"Segment hazırlanamadı.", true, false},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t, httpapi.LLM{Client: c.model})
			id := s.post(t, c.brief)
			got := s.settled(t, id)
			if got.ID != id || got.Brief != c.brief || got.State != c.state || got.StateText != c.text ||
				got.Message != c.message || got.CanRetry != c.canRetry || (got.Conditions != nil) != c.showsConditions {
				t.Errorf("got %+v", got)
			}
			if c.state == "question" {
				q := s.view(t, id).Questions
				want := []string{"“alışveriş yapmayan” ile hangisini kastediyorsunuz?"}
				if q == nil || q.Round != 1 || !reflect.DeepEqual(q.texts(), want) || len(q.Items[0].Options) != 2 {
					t.Errorf("questions %+v", q)
				}
			}
			if c.showsConditions && got.Conditions.Text != "Herkes" {
				t.Errorf("conditions %+v", got.Conditions)
			}
		})
	}
}

// Test 30: every endpoint in every state.
func TestEveryEndpointInEveryState(t *testing.T) {
	release := make(chan struct{})
	s := newSite(t, httpapi.LLM{Client: client(func(ctx context.Context, _ llm.Request) (llm.Response, error) {
		select {
		case <-release:
			return llm.Response{}, errors.New("released")
		case <-ctx.Done():
			return llm.Response{}, ctx.Err()
		}
	}), Mock: true, Examples: []string{"an example"}})
	s.exec(t, `INSERT INTO people VALUES
		(1, 'Ada', 'Er', 'İzmir', 'a@x.example', '+900000000001', true, false, '2025-01-01'),
		(2, 'Can', 'Er', 'İzmir', 'b@x.example', '+900000000002', true, true, '2025-01-01'),
		(3, 'Ece', 'Er', 'Van', 'c@x.example', '+900000000003', false, true, '2025-01-01'),
		(4, 'Oya', 'Er', 'İzmir', 'd@x.example', '+900000000004', false, false, '2025-01-01')`)

	var info struct {
		Mock     bool
		Examples []string
	}
	s.send(t, "GET", "/api/llm", "", 200, &info)
	if !info.Mock || !reflect.DeepEqual(info.Examples, []string{"an example"}) {
		t.Errorf("llm: %+v", info)
	}
	if body := s.send(t, "GET", "/api/campaigns", "", 200, nil); strings.TrimSpace(body) != `{"campaigns":[]}` {
		t.Errorf("an empty list: %s", body)
	}

	for _, path := range []string{"/api/campaigns/999", "/api/campaigns/999/recipients", "/api/campaigns/abc",
		"/api/campaigns/abc/recipients", "/api/campaigns/99999999999999999999"} {
		s.send(t, "GET", path, "", 404, nil)
	}
	s.send(t, "POST", "/api/campaigns/999/segment", "", 404, nil)
	s.send(t, "POST", "/api/campaigns/abc/segment", "", 404, nil)

	id := s.post(t, "a brief")
	one, retry, recipients := fmt.Sprintf("/api/campaigns/%d", id), fmt.Sprintf("/api/campaigns/%d/segment", id),
		fmt.Sprintf("/api/campaigns/%d/recipients", id)

	// Preparing: a second request is refused.
	if c := s.get(t, id); c.State != "preparing" || c.StateText != "Hazırlanıyor" || c.CanRetry || c.Conditions != nil {
		t.Errorf("preparing: %+v", c)
	}
	s.send(t, "POST", retry, "", 409, nil)
	s.send(t, "GET", recipients, "", 409, nil)
	close(release)
	s.settled(t, id)

	const izmir = `{"version":1,"root":{"connective":"and","children":[{"field":"city","operator":"in","cities":["İzmir"]}]}}`
	for _, c := range []struct {
		state, ends, rule, message string
		want, text, shown          string
		retry                      int
	}{
		{"preparing", "-1", "", "", "interrupted", "Yarıda kaldı", "Hazırlık yarıda kaldı.", 202},
		{"question", "1", "", "Hangisi?", "question", "Soru var", "", 202},
		{"unsupported", "1", "", "Desteklenmiyor: yaş.", "unsupported", "Desteklenmiyor", "Desteklenmiyor: yaş.", 202},
		{"not_recognized", "1", "", "", "not_recognized", "Anlaşılamadı", "Mock LLM bu brief'i anlayamadı.", 202},
		{"failed", "1", "", "", "failed", "Hazırlanamadı", "Segment hazırlanamadı.", 202},
		{"ready", "-1", izmir, "", "ready", "Hazır", "", 409},
	} {
		s.exec(t, `UPDATE campaigns SET state = $1, attempt_ends_at = now() + make_interval(hours => $2::int),
			rule = nullif($3, '')::jsonb, message = $4 WHERE id = $5`, c.state, c.ends, c.rule, c.message, id)
		got := s.get(t, id)
		if got.State != c.want || got.StateText != c.text || got.Message != c.shown || got.CanRetry != (c.retry == 202) {
			t.Errorf("%s: %+v", c.want, got)
		}
		var list struct{ Campaigns []campaign }
		s.send(t, "GET", "/api/campaigns", "", 200, &list)
		if len(list.Campaigns) != 1 || list.Campaigns[0].ID != id || list.Campaigns[0].Brief != "a brief" ||
			list.Campaigns[0].State != c.want || list.Campaigns[0].StateText != c.text || list.Campaigns[0].CreatedAt.IsZero() {
			t.Errorf("%s: list %+v", c.want, list)
		}
		if c.state == "ready" {
			want := conditions{Text: "Tümü sağlanmalı", Children: []conditions{{Text: "Şehir: İzmir"}}}
			if got.Conditions == nil || !reflect.DeepEqual(*got.Conditions, want) {
				t.Errorf("ready: conditions %+v", got.Conditions)
			}
			body := s.send(t, "GET", recipients, "", 200, nil)
			const counts = `{"selected":{"sms":2,"email":1,"total":2},"reachable":{"sms":2,"email":2,"total":3},"everyone":false}`
			if strings.TrimSpace(body) != counts {
				t.Errorf("recipients %s, want %s", body, counts)
			}
		} else {
			s.send(t, "GET", recipients, "", 409, nil)
		}
		s.send(t, "POST", retry, "", c.retry, nil)
		if c.retry == 202 {
			// The LLM fails at once from now on.
			if got := s.settled(t, id); got.State != "failed" {
				t.Errorf("%s tried again: %+v", c.want, got)
			}
		}
	}

	// A damaged rule is an error, not a rule.
	s.exec(t, `UPDATE campaigns SET state = 'ready', rule = '{}' WHERE id = $1`, id)
	for _, path := range []string{one, recipients} {
		body := s.send(t, "GET", path, "", 500, nil)
		if !strings.Contains(body, "Kampanyanın kayıtlı segmenti okunamadı.") {
			t.Errorf("%s: %s", path, body)
		}
	}
	s.send(t, "GET", "/api/campaigns", "", 200, nil)
}
