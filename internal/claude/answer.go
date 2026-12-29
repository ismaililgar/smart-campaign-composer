package claude

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/packages/param"

	"campaign-composer/internal/llm"
)

// answer puts the events of one stream together. It is strict, because a rule
// that lost a condition on the way would reach people outside the audience. The
// SDK's Accumulate reports no unfinished input, block or message.
type answer struct {
	piece   func(string)
	started bool
	stopped bool // the stop reason has arrived
	done    bool // message_stop has arrived: the answer counts
	open    bool // the last block is not closed
	blocks  []*block
	usage   llm.Usage
}

type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	Signature string          `json:"signature"`
	Data      string          `json:"data"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	raw       json.RawMessage // as it started
	parts     strings.Builder // of the input
}

type event struct {
	Type    string `json:"type"`
	Index   *int   `json:"index"`
	Message struct {
		Usage usage `json:"usage"`
	} `json:"message"`
	ContentBlock json.RawMessage `json:"content_block"`
	Delta        struct {
		Type        string `json:"type"`
		Text        string `json:"text"`
		Thinking    string `json:"thinking"`
		Signature   string `json:"signature"`
		PartialJSON string `json:"partial_json"`
		StopReason  string `json:"stop_reason"`
	} `json:"delta"`
	Usage usage `json:"usage"`
}

// usage holds only the counts an event names; the others stay as they were.
type usage struct {
	Input      *int64 `json:"input_tokens"`
	Output     *int64 `json:"output_tokens"`
	CacheRead  *int64 `json:"cache_read_input_tokens"`
	CacheWrite *int64 `json:"cache_creation_input_tokens"`
}

func (u usage) addTo(total *llm.Usage) {
	for _, c := range []struct{ from, to *int64 }{
		{u.Input, &total.Input}, {u.Output, &total.Output},
		{u.CacheRead, &total.CacheRead}, {u.CacheWrite, &total.CacheWrite},
	} {
		if c.from != nil {
			*c.to = *c.from
		}
	}
}

type failure struct {
	kind   llm.ErrorKind
	reason string
}

func broken(reason string) *failure { return &failure{llm.Broken, reason} }

// take adds one event, or says why the answer cannot count.
func (a *answer) take(data string) *failure {
	var e event
	if err := json.Unmarshal([]byte(data), &e); err != nil {
		return broken("an event that cannot be read")
	}
	switch e.Type {
	case "message_start":
		if a.started {
			return broken("a second message_start")
		}
		a.started = true
		e.Message.Usage.addTo(&a.usage)
	case "content_block_start":
		b := &block{raw: e.ContentBlock}
		if !a.started || a.stopped || a.open || e.Index == nil || *e.Index != len(a.blocks) ||
			json.Unmarshal(e.ContentBlock, b) != nil {
			return broken("a block out of order")
		}
		a.blocks, a.open = append(a.blocks, b), true
	case "content_block_delta", "content_block_stop":
		if !a.open || e.Index == nil || *e.Index != len(a.blocks)-1 {
			return broken("an event of a block that is not open")
		}
		b := a.blocks[*e.Index]
		if e.Type == "content_block_stop" {
			a.open = false
			return b.close()
		}
		switch {
		case b.Type == "text" && e.Delta.Type == "text_delta":
			b.Text += e.Delta.Text
			if a.piece != nil {
				a.piece(e.Delta.Text)
			}
		case b.Type == "thinking" && e.Delta.Type == "thinking_delta":
			b.Thinking += e.Delta.Thinking
		case b.Type == "thinking" && e.Delta.Type == "signature_delta":
			b.Signature += e.Delta.Signature
		case b.Type == "tool_use" && e.Delta.Type == "input_json_delta":
			b.parts.WriteString(e.Delta.PartialJSON)
		case b.Type == "text" || b.Type == "thinking" || b.Type == "redacted_thinking" || b.Type == "tool_use":
			// Skipping it could lose a part of the block.
			return broken("a delta that does not fit its block")
		}
	case "message_delta":
		if !a.started || a.stopped || a.open {
			return broken("a message_delta out of order")
		}
		a.stopped = true
		e.Usage.addTo(&a.usage)
		switch reason := e.Delta.StopReason; reason {
		case "tool_use", "end_turn":
		case "refusal":
			return &failure{llm.Refused, "stop reason refusal"}
		default:
			return broken("stop reason " + outside(reason, names))
		}
	case "message_stop":
		if !a.stopped {
			return broken("message_stop without a stop reason")
		}
		a.done = true
	}
	return nil
}

// close checks a block that has ended.
func (b *block) close() *failure {
	if b.Type != "tool_use" {
		return nil
	}
	if b.parts.Len() > 0 {
		b.Input = json.RawMessage(b.parts.String())
	}
	input := bytes.TrimSpace(b.Input)
	// Valid refuses half a value and two of them.
	if b.ID == "" || b.Name == "" || !json.Valid(input) || input[0] != '{' {
		return broken("a tool call that is not whole")
	}
	b.Input = input
	return nil
}

// response is what a whole answer holds. Raw is the turn as it is sent back.
func (a *answer) response() llm.Response {
	r := llm.Response{Usage: a.usage}
	var turn []anthropic.ContentBlockParamUnion
	for _, b := range a.blocks {
		switch b.Type {
		case "text":
			r.Text += b.Text
			if b.Text != "" { // the API takes no empty text back
				turn = append(turn, anthropic.NewTextBlock(b.Text))
			}
		case "thinking":
			turn = append(turn, anthropic.NewThinkingBlock(b.Signature, b.Thinking))
		case "redacted_thinking":
			turn = append(turn, anthropic.NewRedactedThinkingBlock(b.Data))
		case "tool_use":
			r.Calls = append(r.Calls, llm.ToolCall{ID: b.ID, Name: b.Name, Input: b.Input})
			turn = append(turn, anthropic.NewToolUseBlock(b.ID, b.Input, b.Name))
		default:
			turn = append(turn, param.Override[anthropic.ContentBlockParamUnion](b.raw))
		}
	}
	r.Raw = turn
	return r
}
