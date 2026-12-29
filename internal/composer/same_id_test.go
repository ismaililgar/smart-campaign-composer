package composer_test

import (
	"context"
	"encoding/json"
	"testing"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/composer"
	"campaign-composer/internal/llm"
)

type answering func(int, llm.Request) llm.Response

type inTurn struct {
	n      int
	answer answering
}

func (i *inTurn) Respond(_ context.Context, r llm.Request) (llm.Response, error) {
	i.n++
	return i.answer(i.n, r), nil
}

// Row 2: two calls with one id are two calls. None of them is run.
func TestTwoCallsWithTheSameIDAreNotRun(t *testing.T) {
	everyone := llm.ToolCall{ID: "same", Name: composer.ProposeSegment, Input: json.RawMessage(`{"everyone":true,"items":[]}`)}
	model := &inTurn{answer: func(n int, r llm.Request) llm.Response {
		if n == 1 {
			return llm.Response{Calls: []llm.ToolCall{everyone, everyone}}
		}
		if last := r.Messages[len(r.Messages)-1]; len(last.Results) != 2 || !last.Results[0].IsError || !last.Results[1].IsError {
			t.Errorf("the calls were answered with %+v, want two errors", last.Results)
		}
		return llm.Response{Calls: []llm.ToolCall{{ID: "other", Name: composer.ReportUnsupported, Input: json.RawMessage(`{"phrase":"kadınlar"}`)}}}
	}}
	result, err := composer.Compose(context.Background(), model, "kadınlar", calendar.Date{Year: 2026, Month: 3, Day: 1})
	if err != nil || result.Kind != composer.Unsupported || model.n != 2 {
		t.Errorf("%+v, %v after %d answers; want the second answer alone", result, err, model.n)
	}
}
