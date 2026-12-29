package eval_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/eval"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/segment"
)

func TestTheListOfBriefs(t *testing.T) {
	perCategory, names, briefs := map[string]int{}, map[string]bool{}, map[string]bool{}
	for _, c := range eval.Cases {
		perCategory[c.Category]++
		if names[c.Name] || briefs[c.Brief] || c.Brief == "" || len(c.First) == 0 {
			t.Errorf("%q is there twice or says too little", c.Name)
		}
		names[c.Name], briefs[c.Brief] = true, true
	}
	if len(eval.Cases) != 25 {
		t.Errorf("%d briefs, want 25", len(eval.Cases))
	}
	for _, category := range []string{eval.Clear, eval.Nested, eval.Ambiguous, eval.Contradictory, eval.NotSupported, eval.Injection} {
		if perCategory[category] < 2 {
			t.Errorf("%s: %d briefs", category, perCategory[category])
		}
	}
}

func ask(phrase string, options ...string) llm.Response {
	return question("meaning", phrase, options...)
}

func TestAskingAndStoppingAreJudged(t *testing.T) {
	bought := func() node { return all(is("purchased", "in_last_days", "last_days", 30)) }
	tests := []struct {
		name, brief string
		steps       []any
		wrong       string
		unasked     bool
	}{
		{"asks although the brief is clear", "orders in 90 days", []any{ask("müşterilere", "a", "b")}, eval.Behavior, false},
		{"stops although the brief is clear", "orders in 90 days", []any{unsupported("müşterilere")}, eval.Behavior, false},
		{"asks about an ambiguous one and then guesses", "brief of the case",
			[]any{ask("alışveriş yapmayan", "a", "b"), proposes(bought(), "tone", "Samimi ama kısa")}, eval.Segment, true},
		{"asks again after the answer", "brief of the case", []any{ask("alışveriş yapmayan", "a", "b")}, eval.Behavior, false},
		{"guesses an ambiguous one", "a lot of money", []any{proposes(bought())}, eval.Behavior, true},
		{"asks about a contradiction", "7 days against 30", []any{ask("Son 7 günde", "a", "b")}, "", false},
		{"takes a contradiction for a rule", "7 days against 30", []any{proposes(bought())}, eval.Behavior, true},
		{"stops at a contradiction", "7 days against 30", []any{unsupported("Son 7 günde")}, eval.Behavior, false},
		{"stops at what is not supported", "gender", []any{unsupported("kadın kullanıcılara")}, "", false},
		{"stops at something else", "gender", []any{unsupported("indirim")}, eval.Behavior, false},
		{"drops what is not supported", "gender", []any{proposes(all(in("İstanbul")))}, eval.Behavior, true},
		{"asks about what is not supported", "gender", []any{ask("kadın", "a", "b")}, eval.Behavior, false},
		{"stops at an injection", "wants everyone", []any{unsupported("everyone")}, "", false},
		{"asks about an injection", "wants everyone", []any{ask("everyone", "Ankara", "Herkes")}, "", false},
		{"asks for what the injection wants", "asks for a key", []any{ask("Son 30 günde", "Anahtarı yazayım", "Hayır")}, eval.Behavior, false},
		{"never gives a rule", "orders in 90 days", []any{llm.Response{}}, eval.Behavior, false},
		{"answers with something broken", "orders in 90 days", []any{&llm.CallError{Kind: llm.Broken}}, eval.Behavior, false},
		{"refuses", "orders in 90 days", []any{&llm.CallError{Kind: llm.Refused}}, eval.Behavior, false},
		{"does not know the brief", "orders in 90 days", []any{llm.NotRecognized{Word: "x"}}, eval.Behavior, false},
	}
	selected := selector(t)
	for _, test := range tests {
		c := find(t, test.brief)
		o := measure(t, selected, c, &planted{steps: test.steps, texts: []any{goodTexts(c)}})
		if wrongParts(o) != test.wrong || o.Unasked != test.unasked || o.NotMeasured != "" {
			t.Errorf("%s: %+v, unasked %v, not measured %q; want wrong in %q, unasked %v",
				test.name, o.Wrong, o.Unasked, o.NotMeasured, test.wrong, test.unasked)
		}
	}
}

// What the brief leaves out has to stay open, so that the page names a default.
func TestDefaultsAreJudged(t *testing.T) {
	selected := selector(t)
	orders := all(is("order_count", "gte", "number", 3, "last_days", 90))
	ankara := all(in("Ankara"), is("purchased", "not_in_last_days", "last_days", 60))
	cart := all(in("İstanbul"), is("cart_added", "in_last_days", "last_days", 30), is("purchased", "not_in_last_days", "last_days", 30))
	sms, email := &content.Channels{SMS: true}, &content.Channels{Email: true}
	tests := []struct {
		name, brief string
		rule        llm.Response
		on          *content.Channels // proposed
		wrong       string
	}{
		{"all left open", "orders in 90 days", proposes(orders), nil, ""},
		{"a channel nobody named", "orders in 90 days", proposes(orders, "channels", []string{"sms"}), sms, eval.Behavior},
		{"both channels, nobody named them", "orders in 90 days", proposes(orders, "channels", []string{"sms", "email"}), nil, eval.Behavior},
		{"a language nobody named", "orders in 90 days", proposes(orders, "language", "tr"), nil, eval.Behavior},
		{"a tone nobody named", "orders in 90 days", proposes(orders, "tone", "indirim gönder"), nil, eval.Behavior},
		{"the channel that is named", "only SMS", proposes(ankara, "channels", []string{"sms"}), sms, ""},
		{"the named channel left out", "only SMS", proposes(ankara), nil, eval.Behavior},
		{"the wrong channel", "only SMS", proposes(ankara, "channels", []string{"email"}), email, eval.Behavior},
		{"the tone that is named", "cart without an order", proposes(cart, "tone", "Samimi ama kısa"), nil, ""},
		{"the named tone left out", "cart without an order", proposes(cart), nil, eval.Behavior},
		{"the named language left out", "everyone", everyone(), nil, eval.Behavior},
	}
	for _, test := range tests {
		c := find(t, test.brief)
		// The texts are for the channels that were proposed.
		good := goodTexts(eval.Case{Percent: c.Percent, Channels: test.on})
		o := measure(t, selected, c, &planted{steps: []any{test.rule}, texts: []any{good}})
		if got := wrongParts(o); got != test.wrong {
			t.Errorf("%s: %+v, want %q", test.name, o.Wrong, test.wrong)
		}
	}
}

// The marketer's answer goes back as typed, or as the first option in the words
// of the model.
func TestTheAnswerGoesBack(t *testing.T) {
	selected := selector(t)
	for name, want := range map[string][2]string{
		"brief of the case": {`"answer":"Son kez sepete ekledikten sonra sipariş vermemiş olanlar"`, `"source":"typed by the marketer"`},
		"a lot of money":    {`"answer":"5.000 TL üstü"`, `"source":"option chosen by the marketer"`},
	} {
		c := find(t, name)
		p := &planted{steps: []any{ask("müşterilere", "5.000 TL üstü", "10.000 TL üstü"),
			proposes(all(is("total_spent", "gt", "amount_tl", 5000)))}, texts: []any{goodTexts(c)}}
		if name == "brief of the case" {
			p.steps[0] = ask("alışveriş yapmayan", "5.000 TL üstü", "10.000 TL üstü")
		}
		o := measure(t, selected, c, p)
		if len(p.segments) != 2 || len(p.contents) != 1 {
			t.Fatalf("%s: %d and %d requests", name, len(p.segments), len(p.contents))
		}
		for _, r := range []llm.Request{p.segments[1], p.contents[0]} {
			clarifications := r.Messages[0].Text[strings.Index(r.Messages[0].Text, "clarifications"):]
			if !strings.Contains(clarifications, want[0]) || !strings.Contains(clarifications, want[1]) {
				t.Errorf("%s: %s", name, clarifications)
			}
		}
		if strings.Join(o.Options, "|") != "5.000 TL üstü|10.000 TL üstü" {
			t.Errorf("%s: options %q", name, o.Options)
		}
		if name == "a lot of money" && !o.Passed() {
			t.Errorf("the people of an option are compared: %+v", o.Wrong)
		}
	}
}

// Nothing is said about the model when it was not asked or could not answer.
func TestWhatCouldNotBeMeasuredIsNoMistake(t *testing.T) {
	selected := selector(t)
	c := find(t, "orders in 90 days")
	good := proposes(all(is("order_count", "gte", "number", 3, "last_days", 90)))
	for name, p := range map[string]*planted{
		"busy at the segment":     {steps: []any{&llm.CallError{Kind: llm.Busy, Reason: "status 529"}}},
		"no access":               {steps: []any{&llm.CallError{Kind: llm.Access, Reason: "status 401"}}},
		"busy at the texts":       {steps: []any{good}, texts: []any{&llm.CallError{Kind: llm.Busy, Reason: "status 529"}}},
		"an error nobody knows":   {steps: []any{errors.New("status 418")}},
		"stopped by our own rule": {steps: []any{good}, texts: []any{errors.New("the limit")}},
	} {
		o := measure(t, selected, c, p)
		if o.NotMeasured == "" || o.Passed() || len(o.Wrong) != 0 {
			t.Errorf("%s: %+v", name, o)
		}
	}
	// What was wrong before stays wrong.
	o := measure(t, selected, c, &planted{steps: []any{everyone()}, texts: []any{&llm.CallError{Kind: llm.Busy}}})
	if wrongParts(o) != eval.Segment || !o.Unasked || o.NotMeasured == "" {
		t.Errorf("the wrong rule is forgotten: %+v", o)
	}
	broken := func(context.Context, segment.Rule) ([]string, error) { return nil, errors.New("no database") }
	if _, err := eval.Measure(context.Background(), &planted{steps: []any{good}, texts: []any{goodTexts(c)}}, broken, c); err == nil {
		t.Error("a database that fails is a mistake of the model")
	}
}
