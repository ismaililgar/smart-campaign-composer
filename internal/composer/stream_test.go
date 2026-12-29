package composer_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/llm"
)

// try is one answer of a streaming client: the pieces it hands over, then what
// Respond returns.
type try struct {
	pieces []string
	answer string
	err    error
}

// streamed runs Stream against tries, the last one repeated, and returns every
// view shown.
func streamed(t *testing.T, on content.Channels, tries ...try) (views []content.Texts, result content.Texts, err error) {
	t.Helper()
	n := 0
	client := respondFunc(func(_ context.Context, r llm.Request) (llm.Response, error) {
		now := tries[min(n, len(tries)-1)]
		n++
		if r.Piece != nil {
			for _, p := range now.pieces {
				r.Piece(p)
			}
		}
		return said(now.answer), now.err
	})
	result, err = composer.Stream(context.Background(), client, contentBrief,
		func(v content.Texts) { views = append(views, v) }, on)
	return views, result, err
}

type respondFunc func(context.Context, llm.Request) (llm.Response, error)

func (f respondFunc) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	return f(ctx, r)
}

// whole is a try whose pieces make up its answer.
func whole(pieces ...string) try { return try{pieces: pieces, answer: strings.Join(pieces, "")} }

// Row 1: every cut, also inside an escape, a surrogate pair and a UTF-8 rune.
func TestEveryViewIsABeginningOfTheRealTexts(t *testing.T) {
	answer := ` { "body" : "a\n\"b\\c\/ \u015f ş İ 😀 \ud83d\ude00 son" , "subject":"ğ😀 konu","sms" : "şu\u0131 mesaj" } `
	want := content.Texts{SMS: "şuı mesaj", Subject: "ğ😀 konu", Body: "a\n\"b\\c/ ş ş İ 😀 😀 son"}
	cuts := map[string][]string{"byte by byte": nil}
	for i := range len(answer) {
		cuts["byte by byte"] = append(cuts["byte by byte"], answer[i:i+1])
	}
	for i := 1; i < len(answer); i++ {
		cuts["cut at "+answer[:i]] = []string{answer[:i], answer[i:]}
	}
	for name, pieces := range cuts {
		views, result, err := streamed(t, bothOn, whole(pieces...))
		if err != nil || result != want {
			t.Fatalf("%q: %+v %v", name, result, err)
		}
		if len(views) != len(pieces)+1 {
			t.Fatalf("%q: %d views, want one at the start and one after each of %d pieces", name, len(views), len(pieces))
		}
		if views[0] != (content.Texts{}) || views[len(views)-1] != want {
			t.Fatalf("%q: first view %+v, last %+v", name, views[0], views[len(views)-1])
		}
		before := content.Texts{}
		for _, v := range views {
			for _, f := range [][3]string{{before.SMS, v.SMS, want.SMS}, {before.Subject, v.Subject, want.Subject}, {before.Body, v.Body, want.Body}} {
				if !strings.HasPrefix(f[1], f[0]) || !strings.HasPrefix(f[2], f[1]) || !utf8.ValidString(f[1]) {
					t.Fatalf("%q: a field went from %q to %q, the real one is %q", name, f[0], f[1], f[2])
				}
			}
			before = v
		}
	}
}

// Row 1: a text is shown before its string is closed, without the piece of a
// character that has not wholly arrived.
func TestATextIsShownAsFarAsItIsWritten(t *testing.T) {
	for _, c := range []struct{ first, want string }{
		{`{"sms":"Mer`, "Mer"},
		{`{"sms":"a\`, "a"},
		{`{"sms":"a\u01`, "a"},
		{`{"sms":"a\ud83d`, "a"},
		{`{"sms":"a\ud83d\ude`, "a"},
		{"{\"sms\":\"a\xc5", "a"},
		{"{\"sms\":\"a\xf0\x9f\x98", "a"},
		{`{"sms":"a\\`, `a\`},
		{`{"sms":"a\"`, `a"`},
	} {
		views, _, _ := streamed(t, content.Channels{SMS: true}, try{pieces: []string{c.first}, answer: `{"sms":"x"}`})
		if want := []content.Texts{{}, {SMS: c.want}}; !slices.Equal(views, want) {
			t.Errorf("%q: views %+v, want %+v", c.first, views, want)
		}
	}
}

// Row 2.
func TestASecondTryStartsEmptyAndAChannelThatIsOffIsNeverShown(t *testing.T) {
	views, result, err := streamed(t, content.Channels{SMS: true},
		whole(`{"sms":"bir","subject":"gizli","body":"gizli"}`), whole(`{"sms":"iki"}`))
	want := []content.Texts{{}, {SMS: "bir"}, {}, {SMS: "iki"}}
	if err != nil || result != (content.Texts{SMS: "iki"}) || !slices.Equal(views, want) {
		t.Errorf("views %+v, result %+v %v; want %+v", views, result, err, want)
	}
	views, _, _ = streamed(t, content.Channels{Email: true}, whole(`{"sms":"gizli","subject":"k","body":"m"}`), whole(`{"subject":"k","body":"m"}`))
	want = []content.Texts{{}, {Subject: "k", Body: "m"}, {}, {Subject: "k", Body: "m"}}
	if !slices.Equal(views, want) {
		t.Errorf("email only: views %+v, want %+v", views, want)
	}
}

// Row 2: what is not a text of a channel that is on is not shown.
func TestOtherThingsInAnAnswerAreNotShown(t *testing.T) {
	for _, c := range []struct{ answer, sms string }{
		{`{"note":"gizli","sms":"ok"}`, "ok"},
		{`{"x":{"sms":"gizli"}}`, ""},
		{`{"x":["sms","gizli"]}`, ""},
		{`{"x":"\"sms\":\"gizli"}`, ""},
		{`{"sms":{"body":"gizli"}}`, ""},
		{`{"sms":["gizli"]}`, ""},
		{`["sms","gizli"]`, ""},
		{`not json "sms":"gizli"`, ""},
		{`}}]] "sms" : : "gizli`, ""},
		{`"gizli"`, ""},
	} {
		var pieces []string
		for i := range len(c.answer) {
			pieces = append(pieces, c.answer[i:i+1])
		}
		views, result, err := streamed(t, content.Channels{SMS: true}, whole(pieces...))
		var invalid *composer.InvalidContent
		if !errors.As(err, &invalid) || result != (content.Texts{}) {
			t.Errorf("%q: %+v %v, want it refused", c.answer, result, err)
		}
		if len(views) != 2*len(pieces)+2 {
			t.Errorf("%q: %d views, want those of two tries", c.answer, len(views))
			continue
		}
		for _, v := range views {
			if v.Subject != "" || v.Body != "" || !strings.HasPrefix(c.sms, v.SMS) {
				t.Errorf("%q: shown %+v", c.answer, v)
				break
			}
		}
		if got := views[len(views)-1].SMS; got != c.sms {
			t.Errorf("%q: the last view has %q, want %q", c.answer, got, c.sms)
		}
	}
}

// Rows 1, 2: only the Response counts for the result.
func TestThePiecesNeverMakeTheResult(t *testing.T) {
	on := content.Channels{SMS: true}
	views, result, err := streamed(t, on, try{pieces: []string{`{"sms":"sahte"}`}, answer: `{"sms":"gercek"}`})
	if err != nil || result.SMS != "gercek" || !slices.Contains(views, content.Texts{SMS: "sahte"}) {
		t.Errorf("result %+v %v, views %+v; want gercek after a view of sahte", result, err, views)
	}
	broken := errors.New("broken")
	views, result, err = streamed(t, on, try{pieces: []string{`{"sms":"tam"}`}, answer: `{"sms":"tam"}`, err: broken})
	if !errors.Is(err, broken) || result != (content.Texts{}) || !slices.Contains(views, content.Texts{SMS: "tam"}) {
		t.Errorf("result %+v %v, views %+v; want the error and no text", result, err, views)
	}
}
