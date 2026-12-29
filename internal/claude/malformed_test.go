package claude_test

import (
	"slices"
	"testing"

	"campaign-composer/internal/llm"
)

// A stream may reach its message_stop and still not hold a whole answer. The SDK
// turns half an input into {} and reports nothing.
func TestAMalformedStreamDoesNotCount(t *testing.T) {
	t.Parallel()
	half := message("tool_use", call(0, "call_1", "first", `{"a":1`))
	whole := message("tool_use", call(0, "call_1", "first", `{"a":1}`))
	isStop := func(e obj) bool { return e["type"] == "content_block_stop" }
	other := start()
	for name, events := range map[string][]obj{
		"half an input":                      half,
		"half an input, block not closed":    slices.DeleteFunc(slices.Clone(half), isStop),
		"whole input, block not closed":      slices.DeleteFunc(slices.Clone(whole), isStop),
		"text, block not closed":             slices.DeleteFunc(message("end_turn", text(0, "whole")), isStop),
		"no message_start":                   whole[1:],
		"a second message_start in one":      slices.Insert(slices.Clone(whole), len(whole)-2, other),
		"two values in one input":            message("tool_use", call(0, "call_1", "first", `{"a":1}`, `{"b":2}`)),
		"an input that is no object":         message("tool_use", call(0, "call_1", "first", `[1]`)),
		"a call without a name":              message("tool_use", call(0, "call_1", "", `{"a":1}`)),
		"message_stop without message_delta": slices.Delete(slices.Clone(whole), len(whole)-2, len(whole)-1),
		"a block after the stop reason":      slices.Insert(slices.Clone(whole), len(whole)-1, call(1, "call_2", "first", `{"b":2}`)...),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client, _ := streaming(t, "", events)
			got, err := respond(t, client, ask())
			refused(t, got, err, llm.Broken)
		})
	}
}
