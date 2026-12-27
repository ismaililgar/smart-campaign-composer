package httpapi_test

import (
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/httpapi"
)

// Row 48: an LLM that only ever sends invisible characters leaves no campaign
// with an empty question.
func TestATextThatStaysInvisibleEndsAsFailed(t *testing.T) {
	for name, model := range map[string]client{
		"a question": calls(composer.AskClarification, `{"question":"\u200b\u2800"}`),
		"a reason":   calls(composer.ReportUnsupported, `{"reason":"\u200b\u2800"}`),
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t, httpapi.LLM{Client: model})
			c := s.settled(t, s.post(t, "a brief"))
			if c.State != "failed" || !c.CanRetry || c.Message != "Segment hazırlanamadı." {
				t.Errorf("got %+v", c)
			}
		})
	}
}
