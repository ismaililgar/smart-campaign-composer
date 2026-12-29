package claude_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/claude"
	"campaign-composer/internal/llm"
)

// limit is how long any single wait of these tests may take.
const limit = time.Second

type obj = map[string]any

type request struct {
	method, path, key, auth string
	body                    []byte
}

// serve is a fake API on 127.0.0.1 that hands every request to answer.
func serve(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) (<-chan request, string) {
	t.Helper()
	seen := make(chan request, 10)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		select {
		case seen <- request{r.Method, r.URL.Path, r.Header.Get("X-Api-Key"), r.Header.Get("Authorization"), body}:
		default:
		}
		w.Header().Set("Content-Type", "text/event-stream")
		answer(w, r)
	}))
	t.Cleanup(s.Close)
	return seen, s.URL
}

func send(w http.ResponseWriter, events ...obj) {
	for _, e := range events {
		data, _ := json.Marshal(e)
		_, _ = io.WriteString(w, "event: "+e["type"].(string)+"\ndata: "+string(data)+"\n\n")
		_ = http.NewResponseController(w).Flush()
	}
}

// streaming is a client of a server that answers every request with the events.
func streaming(t *testing.T, model string, events []obj) (*claude.Client, <-chan request) {
	t.Helper()
	seen, url := serve(t, func(w http.ResponseWriter, _ *http.Request) { send(w, events...) })
	return claude.New(claude.Config{Key: "test-key", Model: model, BaseURL: url}), seen
}

func start() obj {
	return obj{"type": "message_start", "message": obj{
		"id": "msg_1", "type": "message", "role": "assistant", "model": claude.DefaultModel, "content": []any{},
		"stop_reason": nil, "stop_sequence": nil,
		"usage": obj{"input_tokens": 11, "cache_creation_input_tokens": 13, "cache_read_input_tokens": 17, "output_tokens": 1},
	}}
}

// wholeUsage is what start and end report together.
var wholeUsage = llm.Usage{Input: 11, Output: 29, CacheRead: 17, CacheWrite: 13}

func end(reason any) []obj {
	return []obj{
		{"type": "message_delta", "delta": obj{"stop_reason": reason, "stop_sequence": nil}, "usage": obj{"output_tokens": 29}},
		{"type": "message_stop"},
	}
}

func block(index int, content obj, deltas ...obj) []obj {
	events := []obj{{"type": "content_block_start", "index": index, "content_block": content}}
	for _, d := range deltas {
		events = append(events, obj{"type": "content_block_delta", "index": index, "delta": d})
	}
	return append(events, obj{"type": "content_block_stop", "index": index})
}

func thinking(index int) []obj {
	return block(index, obj{"type": "thinking", "thinking": "", "signature": ""},
		obj{"type": "thinking_delta", "thinking": "secret thought"},
		obj{"type": "signature_delta", "signature": "sig-1"})
}

func text(index int, pieces ...string) []obj {
	var deltas []obj
	for _, p := range pieces {
		deltas = append(deltas, textDelta(p))
	}
	return block(index, obj{"type": "text", "text": ""}, deltas...)
}

func textDelta(p string) obj { return obj{"type": "text_delta", "text": p} }

func call(index int, id, name string, parts ...string) []obj {
	var deltas []obj
	for _, p := range parts {
		deltas = append(deltas, obj{"type": "input_json_delta", "partial_json": p})
	}
	return block(index, obj{"type": "tool_use", "id": id, "name": name, "input": obj{}}, deltas...)
}

func message(reason any, blocks ...[]obj) []obj {
	events := []obj{start()}
	for _, b := range blocks {
		events = append(events, b...)
	}
	return append(events, end(reason)...)
}

func respond(t *testing.T, c *claude.Client, r llm.Request) (llm.Response, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*limit)
	defer cancel()
	return c.Respond(ctx, r)
}

func ask() llm.Request {
	return llm.Request{System: "system text", MaxTokens: 100, Messages: []llm.Message{{Text: "brief"}}}
}

// sameJSON reports whether two JSON texts hold the same value.
func sameJSON(a, b []byte) bool {
	var x, y any
	ea, eb := json.Unmarshal(a, &x), json.Unmarshal(b, &y)
	return ea == nil && eb == nil && reflect.DeepEqual(x, y)
}

func marshal(v any) []byte {
	data, _ := json.Marshal(v)
	return data
}

// joined is a content that may be a string or a list of text blocks.
func joined(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	var b strings.Builder
	list, _ := v.([]any)
	for _, item := range list {
		m, _ := item.(obj)
		s, _ := m["text"].(string)
		b.WriteString(s)
	}
	return b.String()
}
