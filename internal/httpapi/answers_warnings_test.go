package httpapi_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
)

// Row 15: a promise that the marketer typed in an answer needs no warning, one
// that stands only in an option of the LLM does.
func TestTheWarningsKnowWhatWasTyped(t *testing.T) {
	s := newSite(t, httpapi.LLM{Client: client(func(ctx context.Context, r llm.Request) (llm.Response, error) {
		if r.Output != nil {
			return llm.Response{Text: textsOf("Kargo ücretsiz", "Merhaba", "Merhaba")}, nil
		}
		if len(messageOf(r).Clarifications) == 0 {
			return calls(composer.AskClarification,
				`{"questions":[{"kind":"no_audience","phrase":null,"options":["Herkese, kargo ücretsiz","B"]}]}`)(ctx, r)
		}
		return calls(composer.ProposeSegment, everyoneRule)(ctx, r)
	})})
	for name, c := range map[string]struct {
		answer string
		warned bool
	}{
		"typed":           {`{"text":"Herkese, kargo ücretsiz"}`, false},
		"only the option": {`{"option":1}`, true},
	} {
		id := open(t, s)
		s.answerWith(t, id, `{"round":1,"answers":[`+c.answer+`]}`, 202)
		warnings, _ := json.Marshal(s.content(t, id, "ready").Content.Warnings)
		if got := strings.Contains(string(warnings), "cretsiz"); got != c.warned {
			t.Errorf("%s: warnings %s, want one about ücretsiz: %v", name, warnings, c.warned)
		}
	}
}
