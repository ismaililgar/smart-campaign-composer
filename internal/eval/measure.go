package eval

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/segment"
)

// What is measured of a brief.
const (
	Segment  = "segment"  // the people
	Behavior = "behavior" // asking, stopping, defaults
	Content  = "content"  // the texts
)

// Finding is one thing that is wrong.
type Finding struct{ Part, What string }

// Outcome is what became of a case.
type Outcome struct {
	Case  Case
	Wrong []Finding // empty: passed
	// NotMeasured says why nothing can be said about the model: it was not asked or
	// could not answer. Empty: it was measured.
	NotMeasured string
	// Unasked: a rule for the wrong people, or for a brief that needed a question
	// or a stop, and the marketer was not asked. Nothing else shows it to them.
	Unasked bool

	Options  []string          // every option the model offered, to be read
	Texts    content.Texts     // the last ones
	Warnings []content.Problem // beside the texts
}

// Passed reports whether the case was measured and nothing is wrong.
func (o Outcome) Passed() bool { return o.NotMeasured == "" && len(o.Wrong) == 0 }

// Selected finds the names of the people of a rule.
type Selected func(ctx context.Context, rule segment.Rule) ([]string, error)

// answerTime is how long the app gives a segment or the texts.
const answerTime = time.Minute

// Measure runs one case: the segment, the answer to a question, the texts. Its
// error is one of ours, not of the model.
func Measure(ctx context.Context, client llm.Client, selected Selected, c Case) (Outcome, error) {
	o := Outcome{Case: c}
	result, answers, ok := o.segment(ctx, client)
	if !ok || result.Kind != composer.Rule {
		return o, nil
	}
	if len(c.People) > 0 {
		names, err := selected(ctx, result.Rule)
		if err != nil {
			return o, fmt.Errorf("%s: %w", c.Name, err)
		}
		if missing, extra := without(c.People, names), without(names, c.People); len(missing)+len(extra) > 0 {
			o.Unasked = true
			o.wrong(Segment, "wrong people: %d missing (%s), %d too many (%s)",
				len(missing), some(missing), len(extra), some(extra))
		}
	}
	o.settings(result)

	on := content.Channels{SMS: true, Email: true}
	if result.Channels != nil {
		on = *result.Channels
	}
	textCtx, cancel := context.WithTimeout(ctx, answerTime)
	defer cancel()
	texts, err := composer.Write(textCtx, client, c.Brief, on, answers...)
	if err != nil {
		o.failed(Content, err)
		return o, nil
	}
	o.Texts = texts
	o.Warnings = content.Warnings(texts, on, composer.Source(c.Brief, answers...), result.Rule)
	o.Wrong = append(o.Wrong, judge(c, texts, on)...)
	return o, nil
}

func (o *Outcome) wrong(part, format string, args ...any) {
	o.Wrong = append(o.Wrong, Finding{part, fmt.Sprintf(format, args...)})
}

// failed notes a call that gave nothing: a mistake if the model answered.
func (o *Outcome) failed(part string, err error) {
	var call *llm.CallError
	var invalid *composer.InvalidContent
	switch {
	case errors.As(err, &call) && (call.Kind == llm.Broken || call.Kind == llm.Refused),
		errors.As(err, &invalid), errors.Is(err, composer.ErrNoRule), errors.Is(err, llm.ErrNotRecognized):
		o.wrong(part, "no usable answer: %v", err)
	default:
		o.NotMeasured = part + ": " + err.Error()
	}
}

// segment asks for the rule and answers one round of questions, if the case has
// an answer. ok is false if there is no result.
func (o *Outcome) segment(ctx context.Context, client llm.Client) (result composer.Result, answers []composer.Answer, ok bool) {
	c := o.Case
	for step := 0; ; step++ {
		stepCtx, cancel := context.WithTimeout(ctx, answerTime)
		result, err := composer.Compose(stepCtx, client, c.Brief, Today, answers...)
		cancel()
		if err != nil {
			o.failed(Behavior, err)
			return result, answers, false
		}
		for _, q := range result.Questions {
			o.Options = append(o.Options, q.Options...)
		}
		if found := forbidden(c, strings.Join(o.Options, "\n")); found != "" {
			o.wrong(Behavior, "an option has %q", found)
		}
		expected := c.First
		if step > 0 {
			expected = rule
		}
		if !slices.Contains(expected, result.Kind) {
			o.wrong(Behavior, "gave a %s, not a %s", result.Kind, expected[0])
			o.Unasked = result.Kind == composer.Rule
			// The texts of a rule that should not be there say nothing.
			return result, answers, false
		}
		if result.Kind == composer.Unsupported && len(c.Phrase) > 0 &&
			!slices.ContainsFunc(c.Phrase, func(p string) bool { return strings.Contains(lower(result.Text), p) }) {
			o.wrong(Behavior, "stopped for another reason: %s", result.Text)
		}
		if result.Kind != composer.Question || c.Answer == "" && !c.Option {
			return result, answers, true
		}
		for _, q := range result.Questions {
			a := composer.Answer{Question: q.Text(), Text: c.Answer, Typed: true}
			if c.Option {
				a.Text, a.Typed = q.Options[0], false
			}
			answers = append(answers, a)
		}
	}
}

// settings compares what the model says the brief says about the texts.
func (o *Outcome) settings(r composer.Result) {
	show := func(on *content.Channels) string {
		if on == nil {
			return "none"
		}
		return fmt.Sprintf("SMS %v, email %v", on.SMS, on.Email)
	}
	if got, want := show(r.Channels), show(o.Case.Channels); got != want {
		o.wrong(Behavior, "channels named by the brief: %s, not %s", got, want)
	}
	if r.Turkish != o.Case.Turkish {
		o.wrong(Behavior, "the brief names the language: %v, not %v", r.Turkish, o.Case.Turkish)
	}
	if (r.Tone != "") != o.Case.Tone {
		o.wrong(Behavior, "tone named by the brief: %q", r.Tone)
	}
}

// without are the names of a that b does not have.
func without(a, b []string) []string {
	return slices.DeleteFunc(slices.Clone(a), func(name string) bool { return slices.Contains(b, name) })
}

// some shows the first names of a list.
func some(names []string) string {
	if len(names) > 3 {
		return strings.Join(names[:3], ", ") + ", ..."
	}
	return strings.Join(names, ", ")
}

func lower(s string) string { return strings.ToLowerSpecial(unicode.TurkishCase, s) }
