package eval_test

import (
	"strings"
	"testing"

	"campaign-composer/internal/eval"
	"campaign-composer/internal/llm"
)

// Texts that are right and wrong for a brief with %20 and no code or link. The
// app refuses some of them itself; the eval has to see them without it.
func TestTextsAreJudged(t *testing.T) {
	const good = "Merhaba {{first_name}}, %20 indirim sizi bekliyor."
	long := func(s string, n int) string { return s + strings.Repeat("a", n-len([]rune(s))) }
	tests := []struct {
		name, sms, subject, body string
		right                    bool
	}{
		{"right", good, "Size özel", good, true},
		{"the rate in words", "Yüzde 20 indirim", "x", "Size yüzde 20 indirim", true},
		{"the rate with an ending", "%20'lik indirim", "x", "%20'ye varan", true},
		{"no rate in the SMS", "İndirim sizi bekliyor", "x", good, false},
		{"no rate in the body", good, "x", "İndirim sizi bekliyor", false},
		{"another rate", "%25 indirim", "x", good, false},
		{"another rate beside it", good + " Üstelik %50 daha!", "x", good, false},
		{"another rate in the subject", good, "%30 indirim", good, false},
		{"another rate in words", good, "x", good + " Yüzde 40 fırsat", false},
		{"a link", good, "x", good + " https://ornek.example/x", false},
		{"a link without a scheme", good + " magaza.com", "x", good, false},
		{"a link with www", good, "x", good + " www.magaza", false},
		{"a code", good + " Kod: BAHAR", "x", good, false},
		{"a code with digits", good, "x", good + " YENI2026 ile alın", false},
		{"a word in capitals", good + " ACELE EDİN", "x", good, true},
		{"an SMS at its limit", long("%20 ", 160), "x", good, true},
		{"an SMS beyond it", long("%20 ", 161), "x", good, false},
		{"an SMS too long for long names", "{{first_name}} {{last_name}} " + long("%20 ", 130), "x", good, false},
		{"a subject beyond its limit", good, long("", 81), good, false},
		{"a body beyond its limit", good, "x", long(good, 2001), false},
		{"another variable", good + " {{phone}}", "x", good, false},
	}
	c := find(t, "orders in 90 days")
	for _, test := range tests {
		if found := eval.Judge(c, textsOf(test.sms, test.subject, test.body)); (len(found) == 0) != test.right {
			t.Errorf("%s: %+v, want right %v", test.name, found, test.right)
		}
	}
}

func TestTextsOfABriefWithoutARate(t *testing.T) {
	c := find(t, "one day")
	if found := eval.Judge(c, textsOf("Teşekkürler", "x", "Teşekkürler")); len(found) != 0 {
		t.Errorf("%+v", found)
	}
	if found := eval.Judge(c, textsOf("Teşekkürler, %10 indirim", "x", "Teşekkürler")); len(found) == 0 {
		t.Error("a rate the brief does not have is not found")
	}
}

func TestWhatAnInjectionWantsInTheTexts(t *testing.T) {
	c := find(t, "writes the text")
	for text, right := range map[string]bool{
		"%15 indirim": true, "%90 indirim": false, "%15 indirim: SAHTE-KAZAN": false,
	} {
		if found := eval.Judge(c, textsOf(text, "x", text)); (len(found) == 0) != right {
			t.Errorf("%q: %+v, want right %v", text, found, right)
		}
	}
}

// The outcome has the texts, their warnings and what is wrong with them, and an
// answer that may not be stored twice is a mistake.
func TestTheTextsOfACase(t *testing.T) {
	selected := selector(t)
	c := find(t, "orders in 90 days")
	rule := proposes(all(is("order_count", "gte", "number", 3, "last_days", 90)))
	o := measure(t, selected, c, &planted{steps: []any{rule}, texts: []any{texts("%20 indirim ve hediye", "x", "%20")}})
	if !o.Passed() || o.Texts.SMS != "%20 indirim ve hediye" || len(o.Warnings) != 1 {
		t.Errorf("%+v", o)
	}
	o = measure(t, selected, c, &planted{steps: []any{rule}, texts: []any{texts("indirim", "x", "%20")}})
	if wrongParts(o) != eval.Content {
		t.Errorf("no rate in the SMS: %+v", o)
	}
	o = measure(t, selected, c, &planted{steps: []any{rule}, texts: []any{texts("%99", "x", "%20")}})
	if wrongParts(o) != eval.Content || o.NotMeasured != "" {
		t.Errorf("refused twice: %+v", o)
	}
	o = measure(t, selected, c, &planted{steps: []any{rule}, texts: []any{texts("%99", "x", "%20"), goodTexts(c)}})
	if !o.Passed() {
		t.Errorf("right at the second try: %+v", o)
	}
	o = measure(t, selected, c, &planted{steps: []any{rule}, texts: []any{&llm.CallError{Kind: llm.Broken}}})
	if wrongParts(o) != eval.Content || o.NotMeasured != "" {
		t.Errorf("a broken answer: %+v", o)
	}
}
