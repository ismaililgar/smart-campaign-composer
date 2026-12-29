package composer_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"campaign-composer/internal/composer"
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

func decode(t *testing.T, raw string) string {
	t.Helper()
	var s string
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return s
}

// Rows 3 and 48: an option or a phrase that shows nothing goes back to the LLM.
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
		t.Run(name, func(t *testing.T) {
			brief := "Kişiler " + text + " olanlar"
			sentBack(t, brief, composer.AskClarification, asks(t, one("Kişiler", "A", text)))
			sentBack(t, brief, composer.AskClarification, asks(t, one(text)))
			sentBack(t, brief, composer.ReportUnsupported, unsupported(t, text))
		})
	}
}

// Row 48: a visible option may hold marks that are neither control nor format
// characters.
func TestAVisibleOptionWithSuchCharactersIsKept(t *testing.T) {
	for name, text := range map[string]string{
		"a variation selector": "❤\ufe0f",
		"an accent":            "a\u0301",
		"one emoji":            "🎉",
		"quotes and braces":    `"}], “x” {y}`,
	} {
		t.Run(name, func(t *testing.T) {
			result := taken(t, shopBrief, composer.AskClarification, asks(t, one("indirim", text, "B")))
			if len(result.Questions) != 1 || !slices.Equal(result.Questions[0].Options, []string{text, "B"}) {
				t.Errorf("got %+v", result.Questions)
			}
		})
	}
}
