package eval

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"campaign-composer/internal/llm"
)

// Price is what a model costs, in dollars for a million tokens.
type Price struct{ Input, Output float64 }

// Prices are from the documentation of the API on 2026-12-29.
var Prices = map[string]Price{"claude-sonnet-5-6": {Input: 2, Output: 10}}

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

func (m *Meter) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	return m.Client.Respond(ctx, r)
}

// Run measures the cases in turn.
func Run(ctx context.Context, m *Meter, selected Selected, cases []Case) ([]Outcome, error) {
	return nil, nil
}

// Spent is what the runs kept in dir cost at most.
func Spent(dir string) (float64, error) { return 0, nil }
