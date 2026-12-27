package composer_test

import (
	"strings"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/llm"
)

// textTools are the tools whose input is a text the marketer is shown.
var textTools = []struct {
	tool, key string
	kind      composer.Kind
}{
	{composer.AskClarification, "question", composer.Question},
	{composer.ReportUnsupported, "reason", composer.Unsupported},
}

// Row 40: a text the database or the screen cannot take goes back to the LLM.
func TestATextThatCannotBeKeptGoesBackAndIsCorrected(t *testing.T) {
	const character, length = "invalid character", "1,000"
	for name, c := range map[string]struct{ written, says string }{ // written: inside the JSON string
		"NUL":                        {`Han\u0000gi?`, character},
		"U+FFFD sent as such":        {"Han\ufffdgi?", character},
		"invalid UTF-8":              {"Han\xffgi?", character},
		"a lone high surrogate":      {`Han\ud800gi?`, character},
		"a lone low surrogate":       {`Han\udc00gi?`, character},
		"1001 letters":               {strings.Repeat("a", 1001), length},
		"1001 Turkish letters":       {strings.Repeat("ğ", 1001), length},
		"1001 emoji":                 {strings.Repeat("🎉", 1001), length},
		"a very long text, 100000 a": {strings.Repeat("a", 100_000), length},
	} {
		for _, tool := range textTools {
			t.Run(tool.key+", "+name, func(t *testing.T) {
				client := &script{responses: []llm.Response{
					respond(call("bad", tool.tool, `{"`+tool.key+`":"`+c.written+`"}`)),
					respond(call("good", tool.tool, `{"`+tool.key+`":"Hangisi?"}`)),
				}}
				result, err := compose(t, client, "İzmir")
				if err != nil || result.Kind != tool.kind || result.Text != "Hangisi?" {
					t.Errorf("got %q with %d runes, %v; want the corrected text", result.Kind, len([]rune(result.Text)), err)
				}
				if len(client.requests) != 2 {
					t.Fatalf("%d requests, want 2", len(client.requests))
				}
				messages := client.requests[1].Messages
				if len(messages) != 3 || len(messages[2].Results) != 1 {
					t.Fatalf("messages of the second request: %d", len(messages))
				}
				if back := messages[2].Results[0]; back.CallID != "bad" || !back.IsError || !strings.Contains(back.Content, c.says) {
					t.Errorf("got %+v, want an error that says %q", back, c.says)
				}
			})
		}
	}
}

// Row 40: the longest text is taken whole, counted in characters.
func TestATextOf1000CharactersIsTakenWhole(t *testing.T) {
	for name, text := range map[string]string{
		"letters":         strings.Repeat("a", 1000),
		"Turkish letters": strings.Repeat("ğ", 1000),
		"emoji":           strings.Repeat("🎉", 1000),
	} {
		for _, tool := range textTools {
			client := &script{responses: []llm.Response{respond(call("t", tool.tool, `{"`+tool.key+`":"`+text+`"}`))}}
			result, err := compose(t, client, "İzmir")
			if err != nil || result.Kind != tool.kind || result.Text != text || len(client.requests) != 1 {
				t.Errorf("%s, %s: %q with %d runes after %d requests, %v", tool.key, name,
					result.Kind, len([]rune(result.Text)), len(client.requests), err)
			}
		}
	}
}

// Row 40: the LLM is told the limit before it writes.
func TestTheToolsOfATextStateItsLimit(t *testing.T) {
	client := &script{responses: []llm.Response{valid}}
	result, err := compose(t, client, "İzmir")
	wantRule(t, result, err)
	told := map[string]bool{}
	for _, offered := range client.requests[0].Tools {
		told[offered.Name] = strings.Contains(offered.Description+string(offered.Schema), "1,000 characters")
	}
	for _, tool := range textTools {
		if !told[tool.tool] {
			t.Errorf("%s does not state the limit", tool.tool)
		}
	}
}
