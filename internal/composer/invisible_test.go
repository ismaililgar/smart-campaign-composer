package composer_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"campaign-composer/internal/llm"
)

// invisible is one of every kind of character that a brief is refused for when
// there is nothing else.
func invisible() []rune {
	runes := []rune{
		' ', '\t', '\n', '\r', '\u00a0', '\u2028', '\u3000',
		// Format characters, the direction marks among them.
		'\u200b', '\u200c', '\u200d', '\u2060', '\ufeff', '\u00ad', '\u061c', '\u200e', '\u200f',
		'\u202a', '\u202b', '\u202c', '\u202d', '\u202e', '\u2066', '\u2067', '\u2068', '\u2069',
		// Combining marks without a letter and variation selectors.
		'\u0301', '\u0307', '\u093e', '\u20dd', '\u180b', '\U000e0100',
		// Blank, although Unicode calls them letters or symbols.
		'\u3164', '\u115f', '\u1160', '\uffa0', '\u2800',
	}
	for r := rune(0xfe00); r <= 0xfe0f; r++ {
		runes = append(runes, r)
	}
	for r := rune(1); r <= 0x9f; r++ {
		if r < 0x20 || r >= 0x7f {
			runes = append(runes, r)
		}
	}
	return runes
}

func input(t *testing.T, key, text string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]string{key: text})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// Row 48: a question or a reason that shows nothing goes back to the LLM.
func TestATextThatShowsNothingGoesBackAndIsCorrected(t *testing.T) {
	texts := map[string]string{}
	var all strings.Builder
	for _, r := range invisible() {
		name := strconv.QuoteRune(r)
		texts[name] = string(r)
		texts[name+" among spaces"] = " " + string(r) + string(r) + " \n"
		all.WriteRune(r)
	}
	texts["all of them together"] = all.String()

	for name, text := range texts {
		for _, tool := range textTools {
			client := &script{responses: []llm.Response{
				respond(call("bad", tool.tool, input(t, tool.key, text))),
				respond(call("good", tool.tool, input(t, tool.key, "Hangisi?"))),
			}}
			result, err := compose(t, client, "İzmir")
			if err != nil || result.Kind != tool.kind || result.Text != "Hangisi?" || len(client.requests) != 2 {
				t.Errorf("%s, %s: %q %q after %d requests, %v", tool.key, name, result.Kind, result.Text,
					len(client.requests), err)
				continue
			}
			back := client.requests[1].Messages[2].Results
			if len(back) != 1 || back[0].CallID != "bad" || !back[0].IsError || !strings.Contains(back[0].Content, tool.key) {
				t.Errorf("%s, %s: got %+v, want an error about the %s", tool.key, name, back, tool.key)
			}
		}
	}
}

// Row 48: a visible text may hold such characters.
func TestAVisibleTextThatHoldsInvisibleCharactersIsKept(t *testing.T) {
	for name, text := range map[string]string{
		"a family of emoji":     "👨\u200d👩\u200d👧",
		"a variation selector":  "❤\ufe0f",
		"a soft hyphen":         "Han\u00adgisi?",
		"an accent":             "a\u0301",
		"direction marks":       "\u200f İzmir \u200b",
		"a filler and a letter": "\u3164x",
		"one emoji":             "🎉",
		"lines":                 "Bir\n\niki",
	} {
		for _, tool := range textTools {
			client := &script{responses: []llm.Response{respond(call("t", tool.tool, input(t, tool.key, text)))}}
			result, err := compose(t, client, "İzmir")
			if err != nil || result.Kind != tool.kind || result.Text != text || len(client.requests) != 1 {
				t.Errorf("%s, %s: %q %q, %v", tool.key, name, result.Kind, result.Text, err)
			}
		}
	}
}
