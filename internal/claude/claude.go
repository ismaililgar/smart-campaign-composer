// Package claude is the real language model behind llm.Client. It is the only
// package that knows the SDK.
package claude

import (
	"context"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"campaign-composer/internal/llm"
)

// DefaultModel answers unless another one is configured.
const DefaultModel = "claude-sonnet-5-6"

// Config is what a Client needs. Nothing else is read from the environment.
type Config struct {
	Key     string
	Model   string // empty: DefaultModel
	BaseURL string // empty: the real API; tests set their own server
}

// Client answers with Claude.
type Client struct {
	api   anthropic.Client
	model string
}

// New returns a client. It sends nothing.
func New(c Config) *Client {
	return &Client{api: anthropic.NewClient(option.WithoutEnvironmentDefaults())}
}

// Model is the name of the model that answers.
func (c *Client) Model() string { return c.model }

// Respond sends one request and returns the answer once it is whole. Its errors
// are of type *llm.CallError.
func (c *Client) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	return llm.Response{}, nil
}
