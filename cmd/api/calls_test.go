package main

import (
	"context"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/mockllm"
)

// Row 16: the process records what each call cost, under the name of the model.
func TestLoginOfTheProcessRecordsEveryCall(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, getenv := environment(t)
	f := newFakeAPI(t)
	for _, extra := range []map[string]string{
		{},
		{"ANTHROPIC_API_KEY": apiSecret, "LLM_BASE_URL": f.url},
		{"ANTHROPIC_API_KEY": apiSecret, "LLM_BASE_URL": f.url, "ANTHROPIC_MODEL": "claude-other-model"},
	} {
		base, stop := processOf(t, with(getenv, extra))
		settled(t, base, post(t, base, mockllm.Examples[1]))
		if err := stop(); err != nil {
			t.Fatal(err)
		}
	}
	type row struct {
		Campaign      int64
		Purpose       string
		Model         string
		Input, Output int64
		Ended         string
	}
	rows, _ := observer.Query(context.Background(),
		"SELECT campaign_id, purpose, model, input_tokens, output_tokens, ended FROM llm_calls ORDER BY id")
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		t.Fatalf("read the recorded calls: %v", err)
	}
	want := []row{
		{1, "segment", "mock", 0, 0, "answered"}, {1, "content", "mock", 0, 0, "answered"},
		{2, "segment", "claude-sonnet-5-6", 1, 2, "answered"}, {2, "content", "claude-sonnet-5-6", 1, 2, "answered"},
		{3, "segment", "claude-other-model", 1, 2, "answered"}, {3, "content", "claude-other-model", 1, 2, "answered"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("recorded\n%v, want\n%v", got, want)
	}
}
