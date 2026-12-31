package eval

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"campaign-composer/internal/llm"
)

// Price is what a model costs, in dollars for a million tokens.
type Price struct{ Input, Output float64 }

// Prices are from the documentation of the API on 2026-12-29.
// That of Haiku holds for prompts up to 100,000 tokens; ours have about 3,000.
var Prices = map[string]Price{
	"claude-sonnet-5-6": {Input: 2, Output: 10},
	"claude-haiku-5-5":  {Input: 0.1, Output: 0.5},
}

// ErrLimit says that the next request could pass the limit of the run.
var ErrLimit = errors.New("the limit of the run is reached")

// Call is one request and its answer as they are kept: no header, no key.
type Call struct {
	Time    time.Time  `json:"time"`
	Model   string     `json:"model"`
	Case    string     `json:"case"`
	Purpose string     `json:"purpose"` // segment or content
	Asked   string     `json:"asked"`   // the last message: the brief, or why the last answer was refused
	Again   bool       `json:"again"`   // the last answer was refused
	Calls   []ToolCall `json:"calls,omitempty"`
	Text    string     `json:"text,omitempty"` // as far as it came, if there is an error
	Error   string     `json:"error,omitempty"`
	Usage   llm.Usage  `json:"usage"`
	Cost    float64    `json:"cost_usd"`
	// AtMost counts against the limits: after an error the real cost is not known.
	AtMost float64 `json:"at_most_usd"`
}

// ToolCall is a call of a tool as it is kept.
type ToolCall struct {
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// Meter is a client that keeps every answer and stops before a limit.
type Meter struct {
	Client llm.Client
	Model  string
	Price  Price     // zero: the mock
	Limit  float64   // dollars
	Out    io.Writer // a line of JSON for each call

	Calls   []Call
	Stopped error // why nothing is asked any more
	name    string
}

// cost is what u costs. No request uses the cache.
func (p Price) cost(u llm.Usage) float64 {
	return (float64(u.Input+u.CacheRead+u.CacheWrite)*p.Input + float64(u.Output)*p.Output) / 1e6
}

// most is what the answer to r may cost. No text here has a token for less than
// two bytes; an earlier answer goes back whole.
func (p Price) most(r llm.Request) float64 {
	size, earlier := len(r.System)+len(r.Output), 0
	for _, t := range r.Tools {
		size += len(t.Name) + len(t.Description) + len(t.Schema)
	}
	for _, m := range r.Messages {
		size += len(m.Text)
		for _, result := range m.Results {
			size += len(result.Content)
		}
		if m.Assistant != nil {
			earlier += r.MaxTokens
		}
	}
	return p.cost(llm.Usage{Input: int64(1000 + size/2 + earlier), Output: int64(r.MaxTokens)})
}

func (m *Meter) spent() (sum float64) {
	for _, c := range m.Calls {
		sum += c.AtMost
	}
	return sum
}

// Respond asks the client, unless the run has stopped, and keeps the answer.
func (m *Meter) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	most := m.Price.most(r)
	if m.Stopped == nil && m.spent()+most > m.Limit {
		m.Stopped = ErrLimit
	}
	if m.Stopped != nil {
		return llm.Response{}, fmt.Errorf("not asked: %w", m.Stopped)
	}
	c := Call{Time: time.Now().UTC(), Model: m.Model, Case: m.name, Purpose: "segment", Again: len(r.Messages) > 1}
	if r.Output != nil {
		c.Purpose = "content"
	}
	if n := len(r.Messages); n > 0 {
		c.Asked = r.Messages[n-1].Text
		for _, result := range r.Messages[n-1].Results {
			c.Asked += result.Content
		}
	}
	var pieces strings.Builder
	if piece := r.Piece; piece != nil {
		r.Piece = func(s string) { pieces.WriteString(s); piece(s) }
	}
	response, err := m.Client.Respond(ctx, r)
	c.Usage, c.Text = response.Usage, response.Text
	for _, call := range response.Calls {
		c.Calls = append(c.Calls, ToolCall{call.Name, readable(call.Input)})
	}
	var failed *llm.CallError
	if errors.As(err, &failed) {
		c.Usage = failed.Usage
	}
	c.Cost = m.Price.cost(c.Usage)
	c.AtMost = c.Cost
	if err != nil {
		c.Error, c.Text = err.Error(), pieces.String()
		c.AtMost = max(c.Cost, most)
		if failed != nil && failed.Kind == llm.Access {
			c.AtMost = c.Cost // refused before anything was written
			m.Stopped = err   // and so will be every other request
		}
	}
	m.Calls = append(m.Calls, c)
	// What was paid for and is not written down would be missing in the sum.
	line, writeErr := json.Marshal(c)
	if writeErr == nil {
		_, writeErr = m.Out.Write(append(line, '\n'))
	}
	if writeErr != nil {
		m.Stopped = fmt.Errorf("an answer could not be kept: %w", writeErr)
		return llm.Response{}, m.Stopped
	}
	return response, err
}

// readable is input, as a string if it is no JSON, which would spoil the line.
func readable(input json.RawMessage) json.RawMessage {
	if json.Valid(input) {
		return input
	}
	quoted, _ := json.Marshal(string(input))
	return quoted
}

// Run measures the cases in turn, one request at a time. A case that could not
// be asked is there too.
func Run(ctx context.Context, m *Meter, selected Selected, cases []Case) ([]Outcome, error) {
	outcomes := make([]Outcome, 0, len(cases))
	for i, c := range cases {
		m.name = c.Name
		o, err := Measure(ctx, m, selected, c)
		if err != nil {
			for _, left := range cases[i:] {
				outcomes = append(outcomes, Outcome{Case: left, NotMeasured: "the run failed: " + err.Error()})
			}
			return outcomes, err
		}
		outcomes = append(outcomes, o)
	}
	return outcomes, nil
}

// Spent is what the runs kept in dir cost at most.
func Spent(dir string) (sum float64, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".jsonl" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return 0, err
		}
		for lines := json.NewDecoder(bytes.NewReader(data)); ; {
			var c Call
			if err := lines.Decode(&c); err == io.EOF {
				break
			} else if err != nil {
				return 0, fmt.Errorf("%s: %w", e.Name(), err)
			}
			sum += c.AtMost
		}
	}
	return sum, nil
}
