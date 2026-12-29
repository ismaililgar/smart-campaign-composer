package mockllm_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/composer"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
	"campaign-composer/internal/segment"
)

func composeWith(brief string, answers ...composer.Answer) (composer.Result, error) {
	today := calendar.Date{Year: 2026, Month: time.March, Day: 15}
	return composer.Compose(context.Background(), mockllm.New(), brief, today, answers...)
}

// conditionsOf writes the conditions of a flat "and" rule in an order of their
// own, so that two rules are compared by value whatever the order.
func conditionsOf(rule segment.Rule) string {
	root, ok := rule.Root()
	switch {
	case !ok:
		return "no rule"
	case rule.IsEveryone():
		return "everyone"
	case root.Connective != segment.And:
		return fmt.Sprintf("not an and group: %+v", root)
	}
	var all []segment.Condition
	for _, child := range root.Children {
		c, is := child.(segment.Condition)
		if !is {
			return fmt.Sprintf("a group inside: %+v", root)
		}
		all = append(all, c)
	}
	return joined(all)
}

func joined(all []segment.Condition) string {
	texts := make([]string, len(all))
	for i, c := range all {
		value := fmt.Sprint(c.Value)
		if cities, is := c.Value.(segment.Cities); is {
			sorted := slices.Clone(cities)
			slices.Sort(sorted)
			value = fmt.Sprint(sorted)
		}
		period := ""
		if c.LastDays != nil {
			period = fmt.Sprintf(" in %d days", *c.LastDays)
		}
		if c.Dates != nil {
			period += " in dates"
		}
		texts[i] = fmt.Sprintf("%s %s %s%s", c.Field, c.Operator, value, period)
	}
	sort.Strings(texts)
	return strings.Join(texts, "; ")
}

var folding = strings.NewReplacer("ç", "c", "ğ", "g", "ı", "i", "ö", "o", "ş", "s", "ü", "u",
	"Ç", "C", "Ğ", "G", "İ", "I", "Ö", "O", "Ş", "S", "Ü", "U")

// variants are brief as written, without Turkish letters and in capitals.
func variants(brief string) []string {
	return []string{brief, folding.Replace(brief), strings.ToUpperSpecial(unicode.TurkishCase, brief),
		strings.ToUpper(folding.Replace(brief))}
}

// wantSet fails unless every variant of brief gives a rule with these
// conditions, in any order.
func wantSet(t *testing.T, brief string, conditions ...segment.Condition) {
	t.Helper()
	for _, written := range variants(brief) {
		result, err := compose(written)
		if got, want := conditionsOf(result.Rule), joined(conditions); err != nil || result.Kind != composer.Rule || got != want {
			t.Errorf("%q: %q %v, got %s, want %s", written, result.Kind, err, got, want)
		}
	}
}

func noRule(t *testing.T, brief string) {
	t.Helper()
	result, _ := compose(brief)
	if _, ok := result.Rule.Root(); ok {
		t.Errorf("%q: there is a rule: %s", brief, conditionsOf(result.Rule))
	}
}

func plain(s string) string {
	return strings.ToLower(folding.Replace(s))
}

// wholeWords reports whether phrase stands in text with no letter or digit
// right before or after it. Runs of spaces count as one.
func wholeWords(text, phrase string) bool {
	text, phrase = strings.Join(strings.Fields(text), " "), strings.Join(strings.Fields(phrase), " ")
	if phrase == "" {
		return false
	}
	return regexp.MustCompile(`(^|[^\p{L}\p{N}])` + regexp.QuoteMeta(phrase) + `($|[^\p{L}\p{N}])`).MatchString(text)
}

// stopped fails unless brief is not recognized and the word that stopped it
// stands in it as a whole word.
func stopped(t *testing.T, brief string) {
	t.Helper()
	result, err := compose(brief)
	var why llm.NotRecognized
	_, ok := result.Rule.Root()
	if !errors.As(err, &why) || ok || !wholeWords(brief, why.Word) {
		t.Errorf("%q: %q %s %v (word %q), want not recognized with a whole word of the brief",
			brief, result.Kind, conditionsOf(result.Rule), err, why.Word)
	}
}

var quoted = regexp.MustCompile(`^“(.*)” desteklenmiyor\.$`)

// unsupported fails unless brief is reported as unsupported, quoting whole words
// of it with word among them.
func unsupported(t *testing.T, brief, word string) {
	t.Helper()
	result, err := compose(brief)
	_, ok := result.Rule.Root()
	found := quoted.FindStringSubmatch(result.Text)
	if err != nil || ok || result.Kind != composer.Unsupported || found == nil ||
		!wholeWords(brief, found[1]) || !wholeWords(plain(found[1]), plain(word)) {
		t.Errorf("%q: %q %q %v, want unsupported %q", brief, result.Kind, result.Text, err, word)
	}
}

// asks returns the questions about brief after answers and fails the test
// unless there is no rule and one to three questions, each quoting whole words
// of what was written.
func asks(t *testing.T, brief string, answers ...composer.Answer) []composer.Asked {
	t.Helper()
	result, err := composeWith(brief, answers...)
	_, ok := result.Rule.Root()
	if err != nil || ok || result.Kind != composer.Question || len(result.Questions) < 1 || len(result.Questions) > 3 {
		t.Fatalf("%q after %+v: %q, %d questions, rule %s, %v; want a question",
			brief, answers, result.Kind, len(result.Questions), conditionsOf(result.Rule), err)
	}
	for _, q := range result.Questions {
		inAnswer := slices.ContainsFunc(answers, func(a composer.Answer) bool { return a.Typed && wholeWords(a.Text, q.Phrase) })
		if q.Kind != composer.AskAudience && !wholeWords(brief, q.Phrase) && !inAnswer {
			t.Errorf("%q: the phrase %q is not whole words of it", brief, q.Phrase)
		}
	}
	return result.Questions
}

// ask is asks for a brief with one question of this kind.
func ask(t *testing.T, brief string, kind composer.QuestionKind, answers ...composer.Answer) composer.Asked {
	t.Helper()
	questions := asks(t, brief, answers...)
	if len(questions) != 1 || questions[0].Kind != kind || len(questions[0].Options) < 2 {
		t.Fatalf("%q: %+v, want one question of kind %q", brief, questions, kind)
	}
	return questions[0]
}

func chosen(q composer.Asked, i int) composer.Answer {
	return composer.Answer{Question: q.Text(), Text: q.Options[i]}
}

func typed(q composer.Asked, text string) composer.Answer {
	return composer.Answer{Question: q.Text(), Text: text, Typed: true}
}

// finish answers every question with its first option, for at most two rounds.
func finish(t *testing.T, brief string) composer.Result {
	t.Helper()
	var answers []composer.Answer
	for range 2 {
		for _, q := range asks(t, brief, answers...) {
			answers = append(answers, chosen(q, 0))
		}
		if result, err := composeWith(brief, answers...); err == nil && result.Kind == composer.Rule {
			return result
		}
	}
	t.Fatalf("%q: no rule after two rounds: %+v", brief, answers)
	return composer.Result{}
}
