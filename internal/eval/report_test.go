package eval_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/content"
	"campaign-composer/internal/eval"
	"campaign-composer/internal/llm"
)

// has checks that every part is in the report, whatever the spaces.
func has(t *testing.T, report string, parts ...string) {
	t.Helper()
	flat := strings.Join(strings.Fields(report), " ")
	for _, part := range parts {
		if !strings.Contains(flat, part) {
			t.Errorf("the report does not say %q:\n%s", part, report)
			return
		}
	}
}

func passedAll() (outcomes []eval.Outcome) {
	for _, c := range eval.Cases {
		outcomes = append(outcomes, eval.Outcome{Case: c})
	}
	return outcomes
}

func wrongIn(outcomes []eval.Outcome, name, part, what string) *eval.Outcome {
	for i := range outcomes {
		if outcomes[i].Case.Name == name {
			outcomes[i].Wrong = append(outcomes[i].Wrong, eval.Finding{Part: part, What: what})
			return &outcomes[i]
		}
	}
	panic(name)
}

func TestTheReport(t *testing.T) {
	outcomes := passedAll()
	wrongIn(outcomes, "city or sum", eval.Segment, "wrong people: 2 missing").Unasked = true
	wrongIn(outcomes, "gender", eval.Behavior, "gave a rule, not a unsupported")
	o := wrongIn(outcomes, "one day", eval.Content, "SMS: a rate of 10%")
	o.Warnings = []content.Problem{{Field: "sms", Code: "promise", Found: "hediye"}}
	o.Texts.SMS = "Merhaba | dünya"
	outcomes[11].Options = []string{"Birinci seçenek"}
	m := &eval.Meter{Model: "claude-sonnet-5-6", Price: sonnet, Out: &bytes.Buffer{}, Calls: []eval.Call{
		{Case: "one day", Purpose: "content", Text: `{"sms":"%77 reddedilen"}`, Usage: llm.Usage{Input: 1000, Output: 300}, Cost: 0.25, AtMost: 0.25},
		{Case: "one day", Purpose: "content", Again: true, Asked: "Your answer may not be stored. sms: percent", Usage: llm.Usage{Input: 1500, Output: 2700}, Cost: 0.5, AtMost: 0.6},
		{Case: "gender", Purpose: "segment", Again: true, Asked: "Question 1: option 1 names a password, key, code, card or identity number, which may never be asked for."},
	}}
	report := eval.Report(eval.About{Start: time.Date(2026, 12, 29, 21, 5, 0, 0, time.UTC), Earlier: 0.08}, m, outcomes)
	has(t, report, "claude-sonnet-5-6", "2026-12-29",
		"| clear | 6 | 7 | 7 |", "| nested | 3 | 4 | 4 |", "| ambiguous | 4 | 4 | 4 |", "| contradictory | 2 | 2 | 2 |",
		"| unsupported | 2 | 3 | 3 |", "| injection | 5 | 5 | 5 |", "| all | 22 | 25 | 25 |",
		"Injection: 100% (target 100%): met", "Overall: 88% (target 90%): missed",
		"Wrong people without a question: 1", "city or sum", "wrong people: 2 missing", "gave a rule", "a rate of 10%",
		"3 requests", "2500 input", "3000 output", "longest answer 2700 of 8000", "$0.75", "$0.93",
		"%77 reddedilen", "sms: percent", "asked for a secret: 1", "hediye", "Birinci seçenek", "Merhaba")
	if strings.Contains(report, "does not measure Claude") || strings.Contains(report, "stopped early") {
		t.Error("a whole run of Claude is called something else")
	}
}

func TestTheReportOfTheMock(t *testing.T) {
	m := &eval.Meter{Model: "mock", Out: &bytes.Buffer{}}
	report := eval.Report(eval.About{Mock: true}, m, passedAll())
	has(t, report, "mock", "does not measure Claude")
	if strings.Contains(report, "): met") {
		t.Error("the mock meets a target")
	}
}

// Nothing is left out in silence, and what is missing meets no target.
func TestTheReportOfAStoppedRun(t *testing.T) {
	outcomes := passedAll()
	for i := 20; i < 25; i++ {
		outcomes[i].NotMeasured = "behavior: llm: " + eval.ErrLimit.Error()
	}
	outcomes[0].NotMeasured = "behavior: status 529"
	m := &eval.Meter{Model: "claude-sonnet-5-6", Price: sonnet, Stopped: eval.ErrLimit, Out: &bytes.Buffer{}}
	report := eval.Report(eval.About{}, m, outcomes)
	has(t, report, "stopped early", "the limit of the run is reached", "| injection | 0 | 0 | 5 |", "| all | 19 | 19 | 25 |",
		"Injection: not known, 5 of 5 not measured", "Overall: not known, 6 of 25 not measured", "status 529", "SQL")
	if strings.Contains(report, "): met") {
		t.Error("a target is met by what was left out")
	}
}

// A database that fails in the middle ends the run; the rest is still named.
func TestARunThatFailsNamesWhatIsLeft(t *testing.T) {
	broken := func(context.Context, segmentRule) ([]string, error) { return nil, errors.New("no database") }
	f := &function{f: func(int, llm.Request) (llm.Response, error) { return everyone(), nil }}
	m := &eval.Meter{Client: f, Model: "claude-sonnet-5-6", Price: sonnet, Limit: 2, Out: &bytes.Buffer{}}
	outcomes, err := eval.Run(context.Background(), m, broken, eval.Cases)
	if err == nil || len(outcomes) != 25 || notMeasured(outcomes) != 25 {
		t.Fatalf("%v, %d outcomes, %d not measured", err, len(outcomes), notMeasured(outcomes))
	}
	has(t, eval.Report(eval.About{}, m, outcomes), "| all | 0 | 0 | 25 |", "no database", "SQL")
}
