package claude_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"campaign-composer/internal/claude"
	"campaign-composer/internal/llm"
)

// Row 4: a piece of an unknown kind may be a part of the answer, so an answer
// that has one is not whole.
func TestAnUnknownPieceOfABlockDoesNotCount(t *testing.T) {
	t.Parallel()
	events := message("end_turn", text(0, "whole"))
	unknown := obj{"type": "content_block_delta", "index": 0, "delta": obj{"type": "new_delta", "text": "more"}}
	i := slices.IndexFunc(events, func(e obj) bool { return e["type"] == "content_block_stop" })
	client, _ := streaming(t, "", slices.Insert(events, i, unknown))
	got, err := respond(t, client, ask())
	refused(t, got, err, llm.Broken)
}

// Row 6: Piece ends the call while the rest of the answer is already here.
func TestAnAnswerThatWasEndedFromInsideDoesNotCount(t *testing.T) {
	t.Parallel()
	client, _ := streaming(t, "", message("end_turn", text(0, "whole")))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := ask()
	r.Piece = func(string) { cancel() }
	got, err := client.Respond(ctx, r)
	if !errors.Is(err, context.Canceled) || got.Text != "" {
		t.Errorf("%+v, %v; want no answer and the end of the context", got, err)
	}
}

// Row 12, P6: the environment of the SDK changes nothing.
func TestTheClientIgnoresTheEnvironment(t *testing.T) {
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "trap-token")
	t.Setenv("ANTHROPIC_CUSTOM_HEADERS", "X-Trap: yes")
	var header http.Header
	_, url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		header = r.Header.Clone()
		send(w, message("end_turn", text(0, "whole"))...)
	})
	client := claude.New(claude.Config{Key: "test-key", BaseURL: url})
	if _, err := client.Respond(context.Background(), ask()); err != nil {
		t.Fatal(err)
	}
	if header.Get("X-Trap") != "" || header.Get("Authorization") == "Bearer trap-token" {
		t.Errorf("the request carries what the environment says: %v, %v", header["X-Trap"], header["Authorization"] != nil)
	}
}
