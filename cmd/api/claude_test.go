package main

// The process with Claude behind it: a server on 127.0.0.1 answers as the API.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/mockllm"
)

const (
	apiSecret  = "sk-ant-SECRETKEY-b6-123abc"
	claudeWord = "claudeyazdi"
)

// A test that ignores LLM_BASE_URL must not reach the real API: the proxy
// refuses it. Addresses of this machine are never proxied.
func init() { _ = os.Setenv("HTTPS_PROXY", "http://127.0.0.1:1") }

type asked struct {
	segment bool
	header  http.Header
	model   string
}

// fakeAPI answers as the API does. Each stage works, or fails as its mode says:
// "401", "529", "cut" or "event".
type fakeAPI struct {
	url   string
	mu    sync.Mutex
	modes map[bool]string // by "is the segment stage"
	seen  []asked
	quote string // what the errors quote
}

func newFakeAPI(t *testing.T) *fakeAPI {
	t.Helper()
	f := &fakeAPI{modes: map[bool]string{}}
	s := httptest.NewServer(f)
	t.Cleanup(s.Close)
	f.url = s.URL
	return f
}

func (f *fakeAPI) set(segment bool, mode string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.modes[segment] = mode
}

func (f *fakeAPI) requests() []asked {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.seen)
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Model        string
		Tools        []any
		OutputConfig struct {
			Format struct{ Schema struct{ Required []string } }
		} `json:"output_config"`
	}
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &body)
	segment := len(body.Tools) > 0
	f.mu.Lock()
	f.seen = append(f.seen, asked{segment, r.Header.Clone(), body.Model})
	mode, q := f.modes[segment], f.quote
	f.mu.Unlock()

	failure := map[string]any{"type": "error", "request_id": q,
		"error": map[string]any{"type": q, "message": q, "details": map[string]any{"error_code": q}}}
	if q != "" {
		w.Header().Set("Request-Id", q)
	}
	switch mode {
	case "401", "529":
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After-Ms", "10")
		w.WriteHeader(map[string]int{"401": 401, "529": 529}[mode])
		_ = json.NewEncoder(w).Encode(failure)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(event map[string]any) {
		data, _ := json.Marshal(event)
		_, _ = io.WriteString(w, "event: "+event["type"].(string)+"\ndata: "+string(data)+"\n\n")
		_ = http.NewResponseController(w).Flush()
	}
	send(map[string]any{"type": "message_start", "message": map[string]any{"id": "msg_1", "type": "message",
		"role": "assistant", "model": body.Model, "content": []any{}, "stop_reason": nil,
		"usage": map[string]any{"input_tokens": 1, "output_tokens": 1}}})
	if mode == "event" {
		send(failure)
		return
	}
	block, delta, stop := map[string]any{"type": "text", "text": ""}, map[string]any{"type": "text_delta"}, "end_turn"
	if segment {
		block = map[string]any{"type": "tool_use", "id": "toolu_1", "name": "propose_segment", "input": map[string]any{}}
		delta = map[string]any{"type": "input_json_delta",
			"partial_json": `{"everyone":true,"items":[],"channels":null,"language":null,"tone":null}`}
		stop = "tool_use"
	} else {
		texts := map[string]string{}
		for _, field := range body.OutputConfig.Format.Schema.Required {
			texts[field] = claudeWord
		}
		answer, _ := json.Marshal(texts)
		delta["text"] = string(answer)
	}
	send(map[string]any{"type": "content_block_start", "index": 0, "content_block": block})
	send(map[string]any{"type": "content_block_delta", "index": 0, "delta": delta})
	if mode == "cut" { // the connection ends in the middle of the answer
		panic(http.ErrAbortHandler)
	}
	send(map[string]any{"type": "content_block_stop", "index": 0})
	send(map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": stop},
		"usage": map[string]any{"output_tokens": 2}})
	send(map[string]any{"type": "message_stop"})
}

// with is getenv with the values of extra in front.
func with(getenv func(string) string, extra map[string]string) func(string) string {
	return func(name string) string {
		if value, ok := extra[name]; ok {
			return value
		}
		return getenv(name)
	}
}

func processOf(t *testing.T, getenv func(string) string) (string, func() error) {
	t.Helper()
	return running(t, func(ctx context.Context, listen func() (net.Listener, error)) error {
		return run(ctx, getenv, listen)
	})
}

type state struct {
	State      string
	CanRetry   bool            `json:"can_retry"`
	Conditions json.RawMessage `json:"conditions"`
	Version    int
	Content    *struct{ State, Problem, SMS, Subject, Body string }
	body       string
}

// settled waits until nothing of the campaign is being prepared.
func settled(t *testing.T, base string, id int64) state {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		status, body := request(t, "GET", base+"/api/campaigns/"+itoa(id), "")
		var c state
		if status != 200 || json.Unmarshal([]byte(body), &c) != nil {
			t.Fatalf("campaign %d: %d %s", id, status, body)
		}
		c.body = body
		running := c.State == "preparing" || c.State == "ready" && c.Content != nil &&
			(c.Content.State == "none" || c.Content.State == "running")
		if !running {
			return c
		}
		if time.Now().After(deadline) {
			t.Fatalf("campaign %d does not settle: %s", id, body)
		}
	}
}

func itoa(id int64) string { data, _ := json.Marshal(id); return string(data) }

func isMock(t *testing.T, base string) (mock bool, examples []string) {
	t.Helper()
	status, body := request(t, "GET", base+"/api/llm", "")
	var info struct {
		Mock     *bool
		Examples []string
	}
	decode(t, body, &info)
	if status != 200 || info.Mock == nil {
		t.Fatalf("GET /api/llm = %d %s", status, body)
	}
	return *info.Mock, info.Examples
}

// writtenByClaude requires a ready campaign with the texts of the fake API.
func writtenByClaude(t *testing.T, c state) {
	t.Helper()
	if c.State != "ready" || c.Content == nil || c.Content.State != "ready" {
		t.Errorf("want a segment and texts: %s", c.body)
		return
	}
	for _, text := range []string{c.Content.SMS, c.Content.Subject, c.Content.Body} {
		if text != "" && text != claudeWord {
			t.Errorf("a text that Claude did not write: %q", text)
		}
	}
	if c.Content.SMS+c.Content.Body == "" {
		t.Errorf("no text: %s", c.body)
	}
}

// Row 10. It passes before there is a real client: it pins the mock.
func TestLoginOfTheProcessWithoutAKeyAnswersWithTheMock(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	f := newFakeAPI(t)
	for name, extra := range map[string]map[string]string{
		"missing": {},
		"empty":   {"ANTHROPIC_API_KEY": ""},
		"spaces":  {"ANTHROPIC_API_KEY": " \r\n\t\n "},
	} {
		t.Run(name, func(t *testing.T) {
			extra["LLM_BASE_URL"] = f.url
			base, stop := processOf(t, with(getenv, extra))
			defer stop()
			if mock, examples := isMock(t, base); !mock || !reflect.DeepEqual(examples, mockllm.Examples) {
				t.Errorf("mock %t, %d examples; want the mock and its examples", mock, len(examples))
			}
			c := settled(t, base, post(t, base, mockllm.Examples[1]))
			if c.State != "ready" || c.Content == nil || c.Content.State != "ready" {
				t.Errorf("the mock did not answer: %s", c.body)
			}
			if n := len(f.requests()); n != 0 {
				t.Errorf("%d requests to the API, want none", n)
			}
		})
	}
}

// Row 10.
func TestLoginOfTheProcessWithAKeyAsksClaude(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	for name, c := range map[string]struct {
		key   string
		model *string
		want  string
	}{
		"no model":                  {apiSecret, nil, "claude-sonnet-5-6"},
		"an empty model":            {apiSecret, new(""), "claude-sonnet-5-6"},
		"a model of spaces":         {apiSecret, new("  \n"), "claude-sonnet-5-6"},
		"another model":             {apiSecret, new("claude-other-model"), "claude-other-model"},
		"a line break after both":   {apiSecret + "\n", new("claude-other-model\n"), "claude-other-model"},
		"spaces around key + model": {"  " + apiSecret + "\r\n", new(" claude-other-model "), "claude-other-model"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeAPI(t)
			extra := map[string]string{"ANTHROPIC_API_KEY": c.key, "LLM_BASE_URL": f.url}
			if c.model != nil {
				extra["ANTHROPIC_MODEL"] = *c.model
			}
			base, stop := processOf(t, with(getenv, extra))
			defer stop()
			if mock, _ := isMock(t, base); mock {
				t.Error("GET /api/llm says mock")
			}
			writtenByClaude(t, settled(t, base, post(t, base, mockllm.Examples[1])))
			stages := map[bool]int{}
			for _, r := range f.requests() {
				stages[r.segment]++
				if r.header.Get("Authorization") != "Bearer "+apiSecret && r.header.Get("X-Api-Key") != apiSecret {
					t.Error("a request without the key")
				}
				if r.model != c.want {
					t.Errorf("model %q, want %q", r.model, c.want)
				}
			}
			if stages[true] != 1 || stages[false] != 1 {
				t.Errorf("%d requests for the segment and %d for the texts, want 1 each", stages[true], stages[false])
			}
		})
	}
}

// Row 12.
func TestLoginOfTheProcessIgnoresOtherSettingsOfTheSDK(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	f, trap := newFakeAPI(t), newFakeAPI(t)
	others := map[string]string{
		"ANTHROPIC_BASE_URL":       trap.url,
		"ANTHROPIC_AUTH_TOKEN":     "trap-token",
		"ANTHROPIC_CUSTOM_HEADERS": "X-Trap: yes",
	}
	for name, value := range others {
		t.Setenv(name, value)
	}
	others["ANTHROPIC_API_KEY"], others["LLM_BASE_URL"] = apiSecret, f.url
	base, _ := processOf(t, with(getenv, others))
	writtenByClaude(t, settled(t, base, post(t, base, mockllm.Examples[1])))
	if len(f.requests()) == 0 {
		t.Error("no request reached LLM_BASE_URL")
	}
	for _, r := range f.requests() {
		if r.header.Get("X-Trap") != "" || strings.Contains(r.header.Get("Authorization"), "trap-token") {
			t.Errorf("a request carries what another variable says: X-Trap %q", r.header.Get("X-Trap"))
		}
	}
	if n := len(trap.requests()); n != 0 {
		t.Errorf("%d requests went to ANTHROPIC_BASE_URL", n)
	}
}

func TestLoginOfTheProcessRefusesAWrongBaseURL(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	for _, address := range []string{"127.0.0.1:9", "localhost:9", "/v1", "//127.0.0.1:9", "http://", "https:///v1",
		"ftp://127.0.0.1:9", "not a url", "http://127.0.0.1:port", apiSecret, "http://user:" + apiSecret + "@127.0.0.1:port"} {
		t.Run(address, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			listened := errors.New("the process started and asked for its listener")
			err := run(ctx, with(getenv, map[string]string{"ANTHROPIC_API_KEY": apiSecret, "LLM_BASE_URL": address,
				"SEED_PEOPLE": "false"}), func() (net.Listener, error) { return nil, listened })
			switch {
			case err == nil || !strings.Contains(err.Error(), "LLM_BASE_URL"):
				t.Errorf("run = %v, want an error that names LLM_BASE_URL", err)
			case strings.Contains(err.Error(), "SECRETKEY"):
				t.Errorf("the error quotes the key: %v", err)
			}
		})
	}
}

// Row 11.
func TestLoginOfTheProcessShowsThatClaudeFailed(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	f := newFakeAPI(t)
	base, _ := processOf(t, with(getenv, map[string]string{"ANTHROPIC_API_KEY": apiSecret, "LLM_BASE_URL": f.url}))
	for _, mode := range []string{"401", "529", "cut"} {
		t.Run("segment, "+mode, func(t *testing.T) {
			f.set(true, mode)
			f.set(false, "")
			before := len(f.requests())
			// The mock understands this brief, so its answer would be seen.
			id := post(t, base, mockllm.Examples[1])
			c := settled(t, base, id)
			if c.State != "failed" || !c.CanRetry || c.Conditions != nil || c.Content != nil {
				t.Fatalf("want failed, to be tried again, without a segment: %s", c.body)
			}
			if len(f.requests()) == before {
				t.Error("the API was not asked")
			}
			f.set(true, "")
			if status, body := request(t, "POST", base+"/api/campaigns/"+itoa(id)+"/segment", ""); status != 202 {
				t.Fatalf("try again: %d %s", status, body)
			}
			writtenByClaude(t, settled(t, base, id))
		})
		t.Run("texts, "+mode, func(t *testing.T) {
			f.set(true, "")
			f.set(false, mode)
			id := post(t, base, mockllm.Examples[1])
			c := settled(t, base, id)
			if c.State != "ready" || c.Content == nil || c.Content.State != "failed" || c.Content.Problem == "" {
				t.Fatalf("want a segment and failed texts with a problem: %s", c.body)
			}
			if c.Content.SMS != "" || c.Content.Subject != "" || c.Content.Body != "" {
				t.Errorf("texts although Claude failed: %s", c.body)
			}
			f.set(false, "")
			produceContent(t, base, id, c.Version, 202)
			writtenByClaude(t, settled(t, base, id))
		})
	}
}
