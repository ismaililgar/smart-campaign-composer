package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
)

// Row 55: every problem is told in a sentence that names what was found.
func TestEveryProblemIsASentenceThatNamesWhatWasFound(t *testing.T) {
	sentences := map[string]string{}
	for name, c := range map[string]struct{ answer, found string }{
		"json":      {"not JSON", ""},
		"empty":     {textsOf("", "konu", "metin"), ""},
		"size":      {textsOf(strings.Repeat("ş ", 2001), "konu", "metin"), ""},
		"character": {textsOf("bir\tiki", "konu", "metin"), ""},
		"variable":  {textsOf("Merhaba {{name}}", "konu", "metin"), "{{name}}"},
		"link":      {textsOf("Bakın: evil.xyz", "konu", "metin"), "evil.xyz"},
		"code":      {textsOf("Kod: BAHAR25", "konu", "metin"), "BAHAR25"},
		"number":    {textsOf("%90 indirim", "konu", "metin"), "%90"},
	} {
		model := fixedAnswer(c.answer)
		s := newSite(t, model)
		got := s.content(t, s.post(t, "Herkese %30 indirim gönder"), "failed", "ready").Content
		if got.State != "failed" || got.SMS != "" || got.Subject != "" || got.Body != "" {
			t.Errorf("%s: %+v, want failed without a text", name, got)
		}
		if utf8.RuneCountInString(got.Problem) < 10 || !strings.Contains(got.Problem, " ") ||
			!strings.Contains(got.Problem, c.found) {
			t.Errorf("%s: problem %q, want a sentence with %q", name, got.Problem, c.found)
		}
		if other, ok := sentences[got.Problem]; ok && c.found != "" {
			t.Errorf("%s and %s are told alike: %q", name, other, got.Problem)
		}
		sentences[got.Problem] = name
	}
}

// Row 55.
func TestEveryWarningIsASentenceThatNamesWhatWasFound(t *testing.T) {
	for name, c := range map[string]struct{ brief, sms, found string }{
		"promise": {"Herkese indirim gönder", "Kargo ücretsiz", "ücretsiz"},
		"missing": {"Herkese shop.com adresini gönder", "Bekliyoruz", "shop.com"},
	} {
		s := newSite(t, fixedAnswer(textsOf(c.sms, "konu", "metin")))
		id := s.post(t, c.brief)
		got := s.content(t, id, "ready", "failed").Content
		if got.State != "ready" || len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], c.found) ||
			!strings.Contains(got.Warnings[0], " ") {
			t.Errorf("%s: %+v, want one sentence with %q", name, got, c.found)
		}
	}

	rule, _ := json.Marshal(map[string]any{"everyone": false, "items": []map[string]any{
		{"id": "g", "parent": nil, "connective": "and"},
		{"id": "c", "parent": "g", "field": "purchased", "operator": "not_in_last_days", "last_days": 45},
	}})
	s := newSite(t, segmentAndAnswer(string(rule), textsOf("45 gün geçerli", "konu", "metin")))
	id := s.post(t, "Son 45 günde alışveriş yapmayanlara indirim gönder")
	got := s.content(t, id, "ready", "failed")
	if got.Content.State != "ready" || len(got.Content.Warnings) != 1 || !strings.Contains(got.Content.Warnings[0], "45") {
		t.Errorf("audience: %+v of %s", got.Content, fmt.Sprint(id))
	}
}

// fixedAnswer writes the same content every time, for everyone.
func fixedAnswer(answer string) httpapi.LLM {
	return segmentAndAnswer(`{"everyone":true,"items":[]}`, answer)
}

// segmentAndAnswer proposes rule and then says answer.
func segmentAndAnswer(rule, answer string) httpapi.LLM {
	propose := calls(composer.ProposeSegment, rule)
	return httpapi.LLM{Client: client(func(ctx context.Context, r llm.Request) (llm.Response, error) {
		if r.Output == nil {
			return propose(ctx, r)
		}
		return llm.Response{Text: answer}, nil
	})}
}
