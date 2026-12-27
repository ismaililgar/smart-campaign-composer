package httpapi_test

import (
	"strings"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/httpapi"
)

// Row 40: an LLM that never corrects its text does not leave a campaign stuck.
func TestATextThatIsNeverCorrectedEndsAsFailed(t *testing.T) {
	for name, model := range map[string]client{
		"a question": calls(composer.AskClarification, `{"question":"a\u0000b"}`),
		"a reason":   calls(composer.ReportUnsupported, `{"reason":"a\u0000b"}`),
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

// Row 40: the longest text is stored and shown whole.
func TestATextOf1000CharactersIsShownWhole(t *testing.T) {
	text := strings.Repeat("ğ🎉", 500)
	for state, model := range map[string]client{
		"question":    calls(composer.AskClarification, `{"question":"`+text+`"}`),
		"unsupported": calls(composer.ReportUnsupported, `{"reason":"`+text+`"}`),
	} {
		s := newSite(t, httpapi.LLM{Client: model})
		c := s.settled(t, s.post(t, "a brief"))
		if c.State != state || c.Message != text {
			t.Errorf("%s: %s with %d runes", state, c.State, len([]rune(c.Message)))
		}
	}
}
