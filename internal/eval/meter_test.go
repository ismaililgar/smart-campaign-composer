package eval_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"campaign-composer/internal/eval"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
)

var sonnet = eval.Prices["claude-sonnet-5-6"]

// function is a model made of a function of the number of the request.
type function struct {
	asked int
	f     func(n int, r llm.Request) (llm.Response, error)
}

func (f *function) Respond(_ context.Context, r llm.Request) (llm.Response, error) {
	f.asked++
	return f.f(f.asked, r)
}

func everybody(context.Context, segmentRule) ([]string, error) { return nil, nil }

func run(t *testing.T, m *eval.Meter) []eval.Outcome {
	t.Helper()
	outcomes, err := eval.Run(context.Background(), m, everybody, eval.Cases)
	if err != nil || len(outcomes) != 25 {
		t.Fatalf("%d outcomes, %v; want one for every brief", len(outcomes), err)
	}
	return outcomes
}

func notMeasured(outcomes []eval.Outcome) (n int) {
	for _, o := range outcomes {
		if o.NotMeasured != "" {
			n++
		}
	}
	return n
}

// Even if every answer is as long as it may be, the limit is not passed.
func TestARunStopsBeforeItsLimit(t *testing.T) {
	for _, limit := range []float64{0, 0.05, 0.3, 2} {
		paid := 0.0
		f := &function{f: func(_ int, r llm.Request) (llm.Response, error) {
			u := llm.Usage{Input: int64(len(r.System)+len(r.Messages[0].Text)) / 2, Output: int64(r.MaxTokens)}
			paid += float64(u.Input)*2/1e6 + float64(u.Output)*10/1e6
			answer := everyone()
			if r.Output != nil {
				answer = texts("a", "a", "a")
			}
			answer.Usage = u
			return answer, nil
		}}
		m := &eval.Meter{Client: f, Model: "claude-sonnet-5-6", Price: sonnet, Limit: limit, Out: &bytes.Buffer{}}
		outcomes := run(t, m)
		if paid > limit {
			t.Errorf("limit %v: %v was paid", limit, paid)
		}
		if limit >= 0.3 && paid < limit-0.15 {
			t.Errorf("limit %v: stopped at %v, too early", limit, paid)
		}
		if !errors.Is(m.Stopped, eval.ErrLimit) || notMeasured(outcomes) == 0 {
			t.Errorf("limit %v: stopped by %v, %d not measured", limit, m.Stopped, notMeasured(outcomes))
		}
		if len(m.Calls) != f.asked {
			t.Errorf("limit %v: %d calls kept, %d made", limit, len(m.Calls), f.asked)
		}
	}
}

func TestAnErrorInTheMiddleStopsOnlyItsBrief(t *testing.T) {
	f := &function{f: func(n int, r llm.Request) (llm.Response, error) {
		if n == 1 {
			return llm.Response{}, &llm.CallError{Kind: llm.Busy, Reason: "status 529", Usage: llm.Usage{Input: 100}}
		}
		return mockllm.New().Respond(context.Background(), r)
	}}
	m := &eval.Meter{Client: f, Model: "claude-sonnet-5-6", Price: sonnet, Limit: 2, Out: &bytes.Buffer{}}
	outcomes := run(t, m)
	if m.Stopped != nil || notMeasured(outcomes) != 1 || outcomes[0].NotMeasured == "" {
		t.Errorf("stopped by %v, %d not measured; want the first only", m.Stopped, notMeasured(outcomes))
	}
	// What the failed call really cost is not known, so the most counts.
	if c := m.Calls[0]; c.Cost != 0.0002 || c.AtMost < 0.08 || !strings.Contains(c.Error, "529") {
		t.Errorf("%+v", c)
	}
}

func TestARunWithoutAccessOrRecordsStopsAtOnce(t *testing.T) {
	refuses := &function{f: func(int, llm.Request) (llm.Response, error) {
		return llm.Response{}, &llm.CallError{Kind: llm.Access, Reason: "status 401"}
	}}
	m := &eval.Meter{Client: refuses, Price: sonnet, Limit: 2, Out: &bytes.Buffer{}}
	if o := run(t, m); refuses.asked != 1 || m.Stopped == nil || notMeasured(o) != 25 {
		t.Errorf("no access: %d requests, stopped by %v", refuses.asked, m.Stopped)
	}
	answers := &function{f: func(int, llm.Request) (llm.Response, error) { return everyone(), nil }}
	m = &eval.Meter{Client: answers, Price: sonnet, Limit: 2, Out: full{}}
	if o := run(t, m); answers.asked != 1 || m.Stopped == nil || notMeasured(o) != 25 {
		t.Errorf("no record: %d requests, stopped by %v", answers.asked, m.Stopped)
	}
}

// full is a disk without room.
type full struct{}

func (full) Write([]byte) (int, error) { return 0, errors.New("no space left") }

// Every line can be read by itself, and holds what was asked and answered.
func TestEveryAnswerIsKept(t *testing.T) {
	c := find(t, "orders in 90 days")
	n := 0
	f := &function{f: func(_ int, r llm.Request) (llm.Response, error) {
		if n++; n == 1 {
			answer := proposes(all(is("order_count", "gte", "number", 3, "last_days", 90)))
			answer.Usage = llm.Usage{Input: 1000, Output: 200}
			answer.Raw = "RAWSECRET"
			return answer, nil
		}
		if n == 2 {
			r.Piece(`{"sms":"yarım`)
			return llm.Response{}, &llm.CallError{Kind: llm.Broken, Reason: "the stream was cut"}
		}
		return texts("%99", "x", "%20"), nil
	}}
	var out bytes.Buffer
	m := &eval.Meter{Client: f, Model: "claude-sonnet-5-6", Price: sonnet, Limit: 2, Out: &out}
	for range 2 {
		if _, err := eval.Run(context.Background(), m, everybody, []eval.Case{c}); err != nil {
			t.Fatal(err)
		}
	}
	var kept []eval.Call
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var one eval.Call
		if err := json.Unmarshal([]byte(line), &one); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		kept = append(kept, one)
	}
	if len(kept) < 3 {
		t.Fatalf("%d lines: %s", len(kept), out.String())
	}
	first, second := kept[0], kept[1]
	if first.Case != c.Name || first.Purpose != "segment" || !strings.Contains(first.Asked, "Son 90 günde") || len(first.Calls) != 1 ||
		first.Calls[0].Name != "propose_segment" || math.Abs(first.Cost-0.004) > 1e-9 || first.AtMost != first.Cost || first.Again {
		t.Errorf("the first: %+v", first)
	}
	if second.Purpose != "content" || second.Text != `{"sms":"yarım` || !strings.Contains(second.Error, "cut") {
		t.Errorf("the cut one: %+v", second)
	}
	if strings.Contains(out.String(), "RAWSECRET") {
		t.Error("the raw blocks are kept")
	}
}

func TestWhatWasSpentBefore(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if spent, err := eval.Spent(dir); spent != 0 || err != nil {
		t.Errorf("nothing yet: %v, %v", spent, err)
	}
	write("a.jsonl", `{"cost_usd":1,"at_most_usd":1.5}`+"\n"+`{"at_most_usd":0.25}`+"\n")
	write("b.jsonl", `{"at_most_usd":0.25}`+"\n")
	write("a.md", "a report")
	if spent, err := eval.Spent(dir); spent != 2 || err != nil {
		t.Errorf("two runs: %v, %v; want 2", spent, err)
	}
	write("c.jsonl", `{"at_most_usd":0.`)
	if _, err := eval.Spent(dir); err == nil {
		t.Error("a file that cannot be read counts as nothing")
	}
	if _, err := eval.Spent(filepath.Join(dir, "missing")); err == nil {
		t.Error("a directory that is missing counts as nothing")
	}
}
