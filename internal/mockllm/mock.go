// Package mockllm stands in for the real model: it reads the brief from the
// request as Claude would and answers with tool calls. It knows exact patterns
// only: every word is explained by one, asked about, or stops the brief.
package mockllm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"campaign-composer/internal/llm"
)

// Examples are the briefs the screen shows.
var Examples = []string{
	"Son 30 günde sepetine ürün ekleyen ve son 30 günde alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun.",
	"Son 90 günde en az 3 sipariş veren müşterilere %20 indirim gönder.",
	"Ankara veya İzmir'de yaşayan ve toplam en az 5.000 TL harcayan müşterilere %15 indirim gönder.",
	// The brief of the case: it leads to a question.
	"Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun.",
}

type mock struct{}

// New returns the mock.
func New() llm.Client { return mock{} }

// Respond answers the brief in the first message of r.
func (mock) Respond(_ context.Context, r llm.Request) (llm.Response, error) {
	var first struct {
		Brief          string          `json:"brief"`
		Clarifications []clarification `json:"clarifications"`
		Channels       []string        `json:"channels"` // of a content call
	}
	if len(r.Messages) == 0 {
		return llm.Response{}, errors.New("mock: there is no message")
	}
	if err := json.Unmarshal([]byte(r.Messages[0].Text), &first); err != nil {
		return llm.Response{}, fmt.Errorf("mock: the first message: %w", err)
	}
	if r.Output != nil {
		return write(first.Brief, first.Clarifications, first.Channels)
	}
	// The mock cannot correct itself: what the loop refused is not understood.
	if len(r.Messages) > 1 {
		return llm.Response{}, llm.ErrNotRecognized
	}
	return read(first.Brief, first.Clarifications)
}

func call(tool string, input any) (llm.Response, error) {
	raw, err := json.Marshal(input)
	if err != nil {
		return llm.Response{}, fmt.Errorf("mock: %w", err)
	}
	return llm.Response{Calls: []llm.ToolCall{{ID: "mock", Name: tool, Input: raw}}}, nil
}
