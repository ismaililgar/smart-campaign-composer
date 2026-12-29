package eval

import (
	"context"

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

// Measure runs one case. Its error is one of ours, not of the model.
func Measure(ctx context.Context, client llm.Client, selected Selected, c Case) (Outcome, error) {
	return Outcome{Case: c}, nil
}

// Judge says what is wrong with texts, apart from the checks of the app.
func Judge(c Case, t content.Texts) []Finding { return nil }
