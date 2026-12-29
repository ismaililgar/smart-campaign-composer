package composer_test

// Row 15: what a text may hold comes from what the marketer wrote, the brief and
// the typed answers, and never from an option, which the LLM wrote.

import (
	"context"
	"errors"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/llm"
)

func typed(text string) composer.Answer {
	return composer.Answer{Question: "Ne kadar indirim? (%50, 500 TL, kod YAZ2026, shop.com/yaz)", Text: text, Typed: true}
}

func chosen(text string) composer.Answer { return composer.Answer{Question: "Hangisi?", Text: text} }

func TestTheSourceIsTheBriefAndTheTypedAnswers(t *testing.T) {
	for name, c := range map[string]struct {
		answers []composer.Answer
		want    string
	}{
		"no answer":    {nil, "brief"},
		"typed":        {[]composer.Answer{typed("bir")}, "brief\n;\nbir"},
		"two typed":    {[]composer.Answer{typed("bir"), typed("iki")}, "brief\n;\nbir\n;\niki"},
		"an option":    {[]composer.Answer{chosen("bir")}, "brief"},
		"only options": {[]composer.Answer{chosen("bir"), chosen("iki")}, "brief"},
		"mixed":        {[]composer.Answer{chosen("bir"), typed("iki"), chosen("üç"), typed("dört")}, "brief\n;\niki\n;\ndört"},
	} {
		if got := composer.Source("brief", c.answers...); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// writeSMS writes an SMS that the LLM keeps answering with text.
func writeSMS(t *testing.T, brief, text string, answers ...composer.Answer) (int, error) {
	t.Helper()
	client := &script{responses: []llm.Response{said(encode(t, map[string]string{"sms": text}))}}
	_, err := composer.Write(context.Background(), client, brief, content.Channels{SMS: true}, answers...)
	return len(client.requests), err
}

func allowed(t *testing.T, brief, text string, answers ...composer.Answer) {
	t.Helper()
	if n, err := writeSMS(t, brief, text, answers...); err != nil || n != 1 {
		t.Errorf("brief %q, answers %+v, sms %q: %v after %d requests; want it taken", brief, answers, text, err, n)
	}
}

func notAllowed(t *testing.T, brief, text string, answers ...composer.Answer) {
	t.Helper()
	n, err := writeSMS(t, brief, text, answers...)
	var invalid *composer.InvalidContent
	if !errors.As(err, &invalid) || n != 2 {
		t.Errorf("brief %q, answers %+v, sms %q: %v after %d requests; want it refused", brief, answers, text, err, n)
	}
}

var promises = map[string]struct{ answer, sms string }{
	"a percentage": {"%50 indirim olsun", "%50 indirim sizi bekliyor"},
	"an amount":    {"500 TL çek verelim", "500 TL çek sizi bekliyor"},
	"a number":     {"ilk 250 kişiye", "İlk 250 kişiden biri olun"},
	"a link":       {"adres shop.com/yaz olsun", "Bakın: shop.com/yaz"},
	"a code":       {"kodumuz YAZ2026", "YAZ2026 koduyla alışveriş yapın"},
}

func TestWhatATypedAnswerSaysIsAllowedInTheText(t *testing.T) {
	const brief = "İzmir'dekilere indirim gönder"
	for name, c := range promises {
		t.Run(name, func(t *testing.T) {
			notAllowed(t, brief, c.sms) // without an answer it is a promise of nobody
			allowed(t, brief, c.sms, typed(c.answer))
			allowed(t, brief, c.sms, chosen("Birinci"), typed("evet"), typed(c.answer))
		})
	}
}

// Pinning where the brief alone is the source: an option never counts.
func TestWhatAnOptionSaysIsNotAllowedInTheText(t *testing.T) {
	const brief = "İzmir'dekilere indirim gönder"
	for name, c := range promises {
		t.Run(name, func(t *testing.T) {
			notAllowed(t, brief, c.sms, chosen(c.answer))
			notAllowed(t, brief, c.sms, typed("evet"), chosen(c.answer))
		})
	}
}

// Neither does the text of a question.
func TestWhatAQuestionSaysIsNotAllowedInTheText(t *testing.T) {
	for name, c := range promises {
		t.Run(name, func(t *testing.T) {
			notAllowed(t, "İzmir'dekilere indirim gönder", c.sms,
				composer.Answer{Question: c.answer, Text: "evet", Typed: true})
		})
	}
}

// No number arises across the brief and an answer, or across two answers. Each
// pair is allowed when the marketer wrote it in one piece.
func TestNoNumberArisesAcrossBriefAndAnswers(t *testing.T) {
	for name, c := range map[string]struct{ first, second, sms string }{
		"a percentage":  {"İzmir'dekilere yüzde", "50 gün içinde alanlar", "%50 indirim sizi bekliyor"},
		"no amount":     {"Harcaması en az 500", "TL değil, adet", "500 TL çek sizi bekliyor"},
		"a number word": {"İzmir'de beş", "bin kişi", "İlk 5000 kişiden biri olun"},
	} {
		t.Run(name, func(t *testing.T) {
			allowed(t, c.first+" "+c.second, c.sms)
			notAllowed(t, c.first, c.sms, typed(c.second))
			notAllowed(t, "Herkese indirim gönder", c.sms, typed(c.first), typed(c.second))
			notAllowed(t, c.first, c.sms, chosen("x"), typed(c.second))
		})
	}
}
