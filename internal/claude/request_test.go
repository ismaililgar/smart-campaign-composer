package claude_test

import (
	"encoding/json"
	"testing"

	"campaign-composer/internal/claude"
	"campaign-composer/internal/llm"
)

const (
	schema = `{"type":"object","properties":{"rule":{"anyOf":[{"type":"object","properties":{"op":{"type":"string","enum":["and","or"]}},"required":["op"],"additionalProperties":false},{"type":"null"}]}},"required":["rule"],"additionalProperties":false}`
	other  = `{"type":"object","properties":{},"required":[],"additionalProperties":false}`
)

type sent struct {
	Model        string          `json:"model"`
	MaxTokens    int             `json:"max_tokens"`
	Stream       bool            `json:"stream"`
	System       any             `json:"system"`
	ToolChoice   json.RawMessage `json:"tool_choice"`
	Thinking     *struct{ Type string }
	Tools        []obj `json:"tools"`
	OutputConfig struct {
		Effort string `json:"effort"`
		Format *struct {
			Type   string          `json:"type"`
			Schema json.RawMessage `json:"schema"`
		} `json:"format"`
	} `json:"output_config"`
	Messages []struct {
		Role    string `json:"role"`
		Content any    `json:"content"`
	} `json:"messages"`
}

func received(t *testing.T, seen <-chan request) (request, sent) {
	t.Helper()
	select {
	case r := <-seen:
		var s sent
		if err := json.Unmarshal(r.body, &s); err != nil {
			t.Fatalf("body is not the expected JSON: %v: %s", err, r.body)
		}
		return r, s
	default:
		t.Fatal("no request reached the server")
		return request{}, sent{}
	}
}

func TestRequestCarriesSettingsAndTools(t *testing.T) {
	t.Parallel()
	tools := []llm.Tool{
		{Name: "first", Description: "the first tool", Schema: json.RawMessage(schema)},
		{Name: "second", Description: "the second tool", Schema: json.RawMessage(other)},
	}
	for name, c := range map[string]struct {
		model, want string
		tools       []llm.Tool
		output      json.RawMessage
		maxTokens   int
	}{
		"default model, tools":    {"", claude.DefaultModel, tools, nil, 1234},
		"configured model, tools": {"claude-other", "claude-other", tools, nil, 77},
		"output schema, no tools": {"", claude.DefaultModel, nil, json.RawMessage(schema), 4321},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client, seen := streaming(t, c.model, message("end_turn", text(0, "ok")))
			if client.Model() != c.want {
				t.Errorf("Model() = %q, want %q", client.Model(), c.want)
			}
			r := ask()
			r.Tools, r.Output, r.MaxTokens = c.tools, c.output, c.maxTokens
			if _, err := respond(t, client, r); err != nil {
				t.Errorf("Respond: %v", err)
			}
			raw, s := received(t, seen)
			if raw.method != "POST" || raw.path != "/v1/messages" || (raw.key != "test-key" && raw.auth != "Bearer test-key") {
				t.Errorf("request %s %s, x-api-key %q, authorization %q", raw.method, raw.path, raw.key, raw.auth)
			}
			if s.Model != c.want || s.MaxTokens != c.maxTokens || !s.Stream || s.OutputConfig.Effort != "medium" {
				t.Errorf("model %q, max_tokens %d, stream %v, effort %q", s.Model, s.MaxTokens, s.Stream, s.OutputConfig.Effort)
			}
			if joined(s.System) != "system text" {
				t.Errorf("system = %v", s.System)
			}
			if s.ToolChoice != nil || (s.Thinking != nil && s.Thinking.Type == "disabled") {
				t.Errorf("tool_choice %s, thinking %+v", s.ToolChoice, s.Thinking)
			}
			if len(s.Tools) != len(c.tools) {
				t.Fatalf("%d tools, want %d", len(s.Tools), len(c.tools))
			}
			for i, tool := range c.tools {
				got := s.Tools[i]
				if got["name"] != tool.Name || got["description"] != tool.Description || got["strict"] != true ||
					!sameJSON(marshal(got["input_schema"]), tool.Schema) {
					t.Errorf("tool %d = %s", i, marshal(got))
				}
			}
			format := s.OutputConfig.Format
			switch {
			case c.output == nil && format != nil:
				t.Errorf("format = %+v without an output schema", format)
			case c.output != nil && (format == nil || format.Type != "json_schema" || !sameJSON(format.Schema, c.output)):
				t.Errorf("format = %+v, want the output schema", format)
			}
		})
	}
}

func TestConversationGoesBackUnchanged(t *testing.T) {
	t.Parallel()
	client, seen := streaming(t, "", message("tool_use",
		thinking(0),
		block(1, obj{"type": "redacted_thinking", "data": "hidden-data"}),
		text(2, "let me ", "look"),
		call(3, "call_1", "first", `{"rule":{"op":"a`, `nd","list":[1,null,"İzmir"]}}`),
		call(4, "call_2", "second"),
	))
	first, err := respond(t, client, ask())
	if err != nil {
		t.Fatalf("first Respond: %v", err)
	}
	if len(first.Calls) != 2 {
		t.Fatalf("first answer has %d calls, want 2", len(first.Calls))
	}
	received(t, seen)
	r := ask()
	r.Messages = append(r.Messages,
		llm.Message{Assistant: &first},
		llm.Message{Results: []llm.ToolResult{{CallID: "call_1", Content: "stored"}, {CallID: "call_2", Content: "refused", IsError: true}}},
	)
	if _, err := respond(t, client, r); err != nil {
		t.Fatalf("second Respond: %v", err)
	}
	_, s := received(t, seen)
	if len(s.Messages) != 3 {
		t.Fatalf("%d messages, want 3", len(s.Messages))
	}
	if m := s.Messages[0]; m.Role != "user" || joined(m.Content) != "brief" {
		t.Errorf("first message = %s %v", m.Role, m.Content)
	}
	want := []obj{
		{"type": "thinking", "thinking": "secret thought", "signature": "sig-1"},
		{"type": "redacted_thinking", "data": "hidden-data"},
		{"type": "text", "text": "let me look"},
		{"type": "tool_use", "id": "call_1", "name": "first", "input": obj{"rule": obj{"op": "and", "list": []any{1, nil, "İzmir"}}}},
		{"type": "tool_use", "id": "call_2", "name": "second", "input": obj{}},
	}
	got, _ := s.Messages[1].Content.([]any)
	if s.Messages[1].Role != "assistant" || len(got) != len(want) {
		t.Fatalf("assistant turn = %s %s", s.Messages[1].Role, marshal(got))
	}
	for i, w := range want {
		g, _ := got[i].(obj)
		for key, value := range w {
			if !sameJSON(marshal(g[key]), marshal(value)) {
				t.Errorf("block %d: %s = %s, want %s", i, key, marshal(g[key]), marshal(value))
			}
		}
	}
	results, _ := s.Messages[2].Content.([]any)
	if s.Messages[2].Role != "user" || len(results) != 2 {
		t.Fatalf("results turn = %s %s", s.Messages[2].Role, marshal(results))
	}
	for i, w := range []llm.ToolResult{{CallID: "call_1", Content: "stored"}, {CallID: "call_2", Content: "refused", IsError: true}} {
		g, _ := results[i].(obj)
		isError, _ := g["is_error"].(bool)
		if g["type"] != "tool_result" || g["tool_use_id"] != w.CallID || joined(g["content"]) != w.Content || isError != w.IsError {
			t.Errorf("result %d = %s", i, marshal(g))
		}
	}
}

func TestAnswerHasCallsTextAndUsage(t *testing.T) {
	t.Parallel()
	one := llm.ToolCall{ID: "call_1", Name: "first", Input: json.RawMessage(`{"a":[1,2]}`)}
	two := llm.ToolCall{ID: "call_2", Name: "second", Input: json.RawMessage(`{}`)}
	for name, c := range map[string]struct {
		events []obj
		text   string
		calls  []llm.ToolCall
	}{
		"one call":  {message("tool_use", thinking(0), call(1, "call_1", "first", `{"a":[1`, `,2]}`)), "", []llm.ToolCall{one}},
		"two calls": {message("tool_use", thinking(0), call(1, "call_1", "first", `{"a":[1,2]}`), call(2, "call_2", "second")), "", []llm.ToolCall{one, two}},
		"no call":   {message("end_turn", thinking(0), text(1, "just ", "text")), "just text", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client, _ := streaming(t, "", c.events)
			got, err := respond(t, client, ask())
			if err != nil {
				t.Fatalf("Respond: %v", err)
			}
			if got.Text != c.text {
				t.Errorf("Text = %q, want %q", got.Text, c.text)
			}
			if got.Usage != wholeUsage {
				t.Errorf("Usage = %+v, want %+v", got.Usage, wholeUsage)
			}
			if len(got.Calls) != len(c.calls) {
				t.Fatalf("Calls = %+v, want %+v", got.Calls, c.calls)
			}
			for i, w := range c.calls {
				if g := got.Calls[i]; g.ID != w.ID || g.Name != w.Name || !sameJSON(g.Input, w.Input) {
					t.Errorf("call %d = %s %s %s", i, g.ID, g.Name, g.Input)
				}
			}
		})
	}
}
