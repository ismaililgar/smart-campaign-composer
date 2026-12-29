// Package llm is the interface to a language model, shared by the mock and the
// real one. One call of Respond is one step; the loop over the steps belongs to
// the caller. It knows nothing of segments or of an SDK.
package llm

import (
	"context"
	"encoding/json"
	"errors"
)

// Client answers one request.
type Client interface {
	Respond(ctx context.Context, r Request) (Response, error)
}

// Request is everything the model sees.
type Request struct {
	System   string
	Tools    []Tool
	Messages []Message
	Output   json.RawMessage // the schema of the answer; Tools is then empty
	// MaxTokens is the most the model may write for this answer, its thinking
	// included. An answer that reaches it is an error.
	MaxTokens int
	// Piece, if set, gets the text of the answer to a request with Output piece by
	// piece while it is written, in order and before Respond returns. The answer
	// is the Response alone.
	Piece func(string) `json:"-"` // no part of what is sent as data
}

// Tool is something the model may call. Schema is the JSON schema of its input.
type Tool struct {
	Name, Description string
	Schema            json.RawMessage
}

// Message is one turn of the conversation: exactly one of its fields is set.
type Message struct {
	Text      string       // from us
	Results   []ToolResult // of the calls of the last response
	Assistant *Response    // an earlier response of the model
}

// Response is what the model answered. Raw belongs to the implementation of
// Client, which gets it back unchanged with the next request.
type Response struct {
	Calls []ToolCall
	Text  string // the answer to a request with Output
	Raw   any
	Usage Usage
}

// Usage is what an answer cost, in tokens. Output holds the thinking too.
type Usage struct {
	Input, Output, CacheRead, CacheWrite int64
}

// ErrorKind says what a failed call means for the marketer.
type ErrorKind string

const (
	Busy    ErrorKind = "busy"    // it does not answer now; later it may
	Access  ErrorKind = "access"  // the key, the credit or the model: trying again does not help
	Refused ErrorKind = "refused" // the model declined to answer
	Broken  ErrorKind = "broken"  // the answer is not whole, or the request was not taken
)

// CallError is a call that gave no answer that may be used. Its text never
// holds the key, the request or a message of the API.
type CallError struct {
	Kind   ErrorKind
	Reason string // for the log: status, type, stop reason, request id
	Usage  Usage  // as far as it is known
	Err    error  // only the end of the context, for errors.Is
}

func (e *CallError) Error() string { return "llm call: " + string(e.Kind) + ": " + e.Reason }

func (e *CallError) Unwrap() error { return e.Err }

// ToolCall is one call of a tool. Input is raw JSON and not to be trusted.
type ToolCall struct {
	ID, Name string
	Input    json.RawMessage
}

// ToolResult answers the call with the same ID.
type ToolResult struct {
	CallID, Content string
	IsError         bool
}

// ErrNotRecognized says that the model does not understand the brief. Only the
// mock returns it.
var ErrNotRecognized = errors.New("the brief is not recognized")

// NotRecognized is ErrNotRecognized with the word of the brief that stopped it.
type NotRecognized struct{ Word string }

func (e NotRecognized) Error() string { return ErrNotRecognized.Error() }

func (e NotRecognized) Is(target error) bool { return target == ErrNotRecognized }
