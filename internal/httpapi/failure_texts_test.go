package httpapi_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/llm"
)

// What each kind of failure says after "Segment hazırlanamadı." or "İçerik
// hazırlanamadı.".
var failureTexts = map[llm.ErrorKind]string{
	llm.Busy:    " Claude şu anda yanıt vermiyor. Biraz sonra yeniden deneyin.",
	llm.Access:  " Claude'a erişilemiyor: anahtarda, kredide ya da model ayarında bir sorun var. Yeniden denemek bunu çözmez; sistemi yöneten kişiye haber verin.",
	llm.Refused: " Claude bu brief'e kullanılabilir bir yanıt vermedi. Yeniden deneyin; olmazsa brief'i değiştirip yeni bir kampanya oluşturun.",
	llm.Broken:  " Claude bu brief'e kullanılabilir bir yanıt vermedi. Yeniden deneyin; olmazsa brief'i değiştirip yeni bir kampanya oluşturun.",
	"":          "", // no error of a call
	"new kind":  "",
}

func failing(kind llm.ErrorKind) error {
	if kind == "" {
		return errors.New("sk-secret")
	}
	return &llm.CallError{Kind: kind, Reason: "sk-secret"}
}

// Row 18: after a failed segment the brief and the answers are still there.
func TestAFailedSegmentSaysWhatHelps(t *testing.T) {
	t.Parallel()
	for kind, text := range failureTexts {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			n := 0
			s := named(t, "m", func(ctx context.Context, r llm.Request) (llm.Response, error) {
				if n++; n == 1 {
					return calls(composer.AskClarification,
						`{"questions":[{"kind":"no_audience","phrase":null,"options":["Herkese","Yenilere"]}]}`)(ctx, r)
				}
				return llm.Response{}, failing(kind)
			})
			id := s.post(t, "a brief")
			if c := s.settled(t, id); c.State != "question" {
				t.Fatalf("%+v, want a question", c)
			}
			s.answerWith(t, id, `{"round":1,"answers":[{"option":2}]}`, 202)
			c := s.reaches(t, id, "failed")
			if c.Message != "Segment hazırlanamadı."+text {
				t.Errorf("message %q, want %q", c.Message, "Segment hazırlanamadı."+text)
			}
			if !c.CanRetry || c.Brief != "a brief" || len(c.Answered) != 1 || c.Answered[0].Answer != "Yenilere" {
				t.Errorf("want the brief, the answer and a new try: %+v", c)
			}
			var list struct{ Campaigns []campaign }
			s.send(t, "GET", "/api/campaigns", "", 200, &list)
			if len(list.Campaigns) != 1 || list.Campaigns[0].Message != c.Message {
				t.Errorf("the list says %+v", list.Campaigns)
			}
		})
	}
}

// Row 18: after a failed new text the earlier one is still there.
func TestAFailedTextSaysWhatHelps(t *testing.T) {
	t.Parallel()
	for kind, text := range failureTexts {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			texts := 0
			s := named(t, "m", func(ctx context.Context, r llm.Request) (llm.Response, error) {
				if r.Output == nil {
					return calls(composer.ProposeSegment, `{"everyone":true,"items":[]}`)(ctx, r)
				}
				if texts++; texts == 1 {
					return llm.Response{Text: numbered(1)}, nil
				}
				return llm.Response{}, failing(kind)
			})
			id := s.post(t, simpleBrief)
			before := s.content(t, id, "ready")
			s.produceAgain(t, id, before.Version)
			after := s.content(t, id, "failed")
			if after.Content.Problem != "İçerik hazırlanamadı."+text {
				t.Errorf("problem %q, want %q", after.Content.Problem, "İçerik hazırlanamadı."+text)
			}
			if after.Content.SMS != before.Content.SMS || after.Content.Body != before.Content.Body {
				t.Errorf("the earlier text is gone: %+v", after.Content)
			}
			if strings.Contains(fmt.Sprint(after.Content), "secret") {
				t.Error("the error itself is shown")
			}
		})
	}
}
