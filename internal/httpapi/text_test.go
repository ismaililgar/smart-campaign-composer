package httpapi_test

import (
	"slices"
	"strings"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/httpapi"
)

// Row 40: an LLM that never corrects its text does not leave a campaign stuck.
func TestATextThatIsNeverCorrectedEndsAsFailed(t *testing.T) {
	for name, model := range map[string]client{
		"a question": calls(composer.AskClarification, `{"questions":[{"kind":"no_audience","phrase":null,"options":["a\u0000b","B"]}]}`),
		"a reason":   calls(composer.ReportUnsupported, `{"phrase":"a\u0000b"}`),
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

// Row 40: the longest option and phrase are stored and shown whole.
func TestTheLongestTextsAreShownWhole(t *testing.T) {
	option, phrase := strings.Repeat("ğ🎉", 150), strings.Repeat("ğ", 60)
	brief := phrase + " gönder"

	s := newSite(t, httpapi.LLM{Client: calls(composer.AskClarification,
		`{"questions":[{"kind":"meaning","phrase":"`+phrase+`","options":["`+option+`","B"]}]}`)})
	v := s.reaches(t, s.post(t, brief), "question")
	want := []string{"“" + phrase + "” ile hangisini kastediyorsunuz?"}
	if q := v.Questions; q == nil || !slices.Equal(q.texts(), want) || q.Items[0].Options[0] != option {
		t.Errorf("questions %+v", v.Questions)
	}

	s = newSite(t, httpapi.LLM{Client: calls(composer.ReportUnsupported, `{"phrase":"`+phrase+`"}`)})
	c := s.settled(t, s.post(t, brief))
	if c.State != "unsupported" || c.Message != "“"+phrase+"” desteklenmiyor." {
		t.Errorf("%s %q", c.State, c.Message)
	}
}
