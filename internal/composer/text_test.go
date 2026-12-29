package composer_test

import (
	"strings"
	"testing"
	"unicode"

	"campaign-composer/internal/composer"
)

// Rows 3 and 40: a character the database or the screen cannot take, or that
// turns or hides a text, goes back to the LLM.
func TestATextThatCannotBeKeptGoesBackAndIsCorrected(t *testing.T) {
	for name, written := range map[string]string{ // written: inside the JSON string
		"NUL":                   `Han\u0000gi`,
		"U+FFFD sent as such":   "Han\ufffdgi",
		"invalid UTF-8":         "Han\xffgi",
		"a lone high surrogate": `Han\ud800gi`,
		"a lone low surrogate":  `Han\udc00gi`,
		"a line break":          `Han\ngi`,
		"a carriage return":     `Han\rgi`,
		"a tab":                 `Han\tgi`,
		"an escape":             `Han\u001bgi`,
		"a delete":              `Han\u007fgi`,
		"a C1 control":          `Han\u0085gi`,
		"left to right mark":    `Han\u200egi`,
		"right to left mark":    `Han\u200fgi`,
		"arabic letter mark":    `Han\u061cgi`,
		"an embedding":          `Han\u202agi`,
		"an override":           `Han\u202egi`,
		"an isolate":            `Han\u2066gi`,
		"the end of an isolate": `Han\u2069gi`,
		"a zero width space":    `Han\u200bgi`,
		"a zero width joiner":   `Han\u200dgi`,
		"a soft hyphen":         `Han\u00adgi`,
		"a byte order mark":     `Han\ufeffgi`,
		"a tag character":       `Han\udb40\udc41gi`,
	} {
		t.Run(name, func(t *testing.T) {
			// The brief holds what the phrase quotes, as far as a decoder reads it,
			// so that only the character can refuse it.
			decoded := decode(t, `"`+written+`"`)
			brief := "Kişiler " + decoded + " olanlar"
			sentBack(t, brief, composer.AskClarification,
				`{"questions":[{"kind":"meaning","phrase":"Kişiler","options":["`+written+`","B"]}]}`)
			if strings.TrimFunc(decoded, func(r rune) bool { return !unicode.IsSpace(r) }) != "" {
				return // in a phrase a line break counts as a space, and is shown as one
			}
			sentBack(t, brief, composer.AskClarification,
				`{"questions":[{"kind":"meaning","phrase":"`+written+`","options":["A","B"]}]}`)
			sentBack(t, brief, composer.ReportUnsupported, `{"phrase":"`+written+`"}`)
		})
	}
}
