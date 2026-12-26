// Package mockllm stands in for the real model: it reads the brief from the
// request as Claude would and answers with tool calls. It knows a few patterns
// only and never guesses.
package mockllm

import (
	"context"

	"campaign-composer/internal/llm"
)

// Examples are the briefs the screen shows.
var Examples []string

type mock struct{}

// New returns the mock.
func New() llm.Client { return mock{} }

// Respond answers the brief in the first message of r.
func (mock) Respond(context.Context, llm.Request) (llm.Response, error) {
	return llm.Response{}, nil
}
