// Package claude is the real language model behind llm.Client. It is the only
// package that knows the SDK.
package claude

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/anthropics/anthropic-sdk-go/v2/packages/param"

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
	opts := []option.RequestOption{
		option.WithoutEnvironmentDefaults(),
		// A key read from a file often ends with a line break, which no header takes.
		option.WithAPIKey(strings.TrimSpace(c.Key)),
		// A redirect would carry the brief to another host and take its answer.
		option.WithHTTPClient(&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}}),
	}
	if c.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(c.BaseURL))
	}
	if c.Model == "" {
		c.Model = DefaultModel
	}
	return &Client{api: anthropic.NewClient(opts...), model: c.Model}
}

// Model is the name of the model that answers.
func (c *Client) Model() string { return c.model }

// Respond sends one request and returns the answer once it is whole. Its errors
// are of type *llm.CallError.
func (c *Client) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	params, err := c.params(r)
	if err != nil {
		return llm.Response{}, &llm.CallError{Kind: llm.Broken, Reason: err.Error()}
	}
	var httpResponse *http.Response
	stream := c.api.Messages.NewStreaming(ctx, params, option.WithResponseInto(&httpResponse))
	defer func() { _ = stream.Close() }()

	a := answer{piece: r.Piece}
	var failed *failure
	// The context is looked at after every event: Piece may have cancelled it
	// while the rest of the answer is already here.
	for !a.done && failed == nil && ctx.Err() == nil && stream.Next() {
		failed = a.take(stream.Current().RawJSON())
	}
	if a.done {
		return a.response(), nil
	}

	var requestID string
	if httpResponse != nil {
		requestID = httpResponse.Header.Get("request-id")
	}
	e := &llm.CallError{Usage: a.usage}
	var reason []string
	switch {
	case failed != nil:
		e.Kind, reason = failed.kind, []string{failed.reason}
	case ctx.Err() != nil:
		e.Kind, e.Err, reason = llm.Busy, ctx.Err(), []string{ctx.Err().Error()}
	default:
		var apiError *anthropic.Error
		if errors.As(stream.Err(), &apiError) {
			requestID = apiError.RequestID
		}
		e.Kind, reason = classify(stream.Err(), a.started)
	}
	if requestID != "" {
		reason = append(reason, "request "+outside(requestID, requestIDs))
	}
	e.Reason = strings.Join(reason, ", ")
	return llm.Response{}, e
}

func (c *Client) params(r llm.Request) (anthropic.MessageNewParams, error) {
	p := anthropic.MessageNewParams{
		Model:        anthropic.Model(c.model),
		MaxTokens:    int64(r.MaxTokens),
		OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffortMedium},
	}
	if r.System != "" {
		p.System = []anthropic.TextBlockParam{{Text: r.System}}
	}
	// The schemas are put in as they are: the typed fields would rewrite them.
	if r.Output != nil {
		p.OutputConfig.Format = param.Override[anthropic.JSONOutputFormatParam](
			map[string]any{"type": "json_schema", "schema": r.Output})
	}
	for _, t := range r.Tools {
		p.Tools = append(p.Tools, anthropic.ToolUnionParam{OfTool: &anthropic.ToolParam{
			Name:        t.Name,
			Description: anthropic.String(t.Description),
			InputSchema: param.Override[anthropic.ToolInputSchemaParam](t.Schema),
			Strict:      anthropic.Bool(true),
		}})
	}
	for _, m := range r.Messages {
		switch {
		case m.Assistant != nil:
			blocks, ok := m.Assistant.Raw.([]anthropic.ContentBlockParamUnion)
			if !ok {
				return p, errors.New("an earlier response is not one of this client")
			}
			p.Messages = append(p.Messages, anthropic.NewAssistantMessage(blocks...))
		case m.Results != nil:
			blocks := make([]anthropic.ContentBlockParamUnion, len(m.Results))
			for i, result := range m.Results {
				blocks[i] = anthropic.NewToolResultBlock(result.CallID, result.Content, result.IsError)
			}
			p.Messages = append(p.Messages, anthropic.NewUserMessage(blocks...))
		default:
			p.Messages = append(p.Messages, anthropic.NewUserMessage(anthropic.NewTextBlock(m.Text)))
		}
	}
	return p, nil
}

// classify says what an error of the SDK means. Its text is never used: it may
// quote the key, the request and a message of the API.
func classify(err error, started bool) (llm.ErrorKind, []string) {
	var apiError *anthropic.Error
	if errors.As(err, &apiError) {
		status := apiError.StatusCode
		reason := []string{"status " + strconv.Itoa(status)}
		if t := string(apiError.Type()); t != "" {
			reason = append(reason, "type "+outside(t, names))
		}
		switch {
		case status == 200: // an error event in the stream
			return llm.Busy, reason
		case status >= 400 && status <= 404,
			status == 429 && apiError.ErrorCode() == anthropic.ErrorCodeEnforcedSpendLimitReached:
			return llm.Access, reason
		case status == 408 || status == 409 || status == 429 || status >= 500:
			return llm.Busy, reason
		}
		return llm.Broken, reason
	}
	var syntax *json.SyntaxError
	var wrongType *json.UnmarshalTypeError
	var marshal *json.MarshalerError
	switch {
	case errors.As(err, &syntax), errors.As(err, &wrongType):
		return llm.Broken, []string{"an event that cannot be read"}
	case errors.As(err, &marshal):
		return llm.Broken, []string{"the request cannot be written"}
	case started:
		return llm.Broken, []string{"the stream was cut"}
	case err != nil:
		return llm.Busy, []string{"no connection"}
	}
	return llm.Broken, []string{"the stream ended before the answer"}
}

// The forms of what the API names. A key fits neither.
var (
	names      = regexp.MustCompile(`^[a-z_]{1,64}$`)
	requestIDs = regexp.MustCompile(`^req_[A-Za-z0-9]{1,60}$`)
)

// outside is a word that came from outside, as far as it may go into a log.
func outside(s string, form *regexp.Regexp) string {
	if !form.MatchString(s) {
		return "unreadable"
	}
	return s
}
