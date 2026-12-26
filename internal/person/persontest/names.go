// Package persontest holds the examples that both the Go check and the
// database constraint are tested against, so the two cannot drift apart.
package persontest

import "strings"

// NameCase is one first or last name and whether it must be accepted.
type NameCase struct {
	Label string
	Name  string
	Valid bool
}

// NameCases lists accepted and rejected names.
var NameCases = []NameCase{
	{"plain", "Ayse", true},
	{"Turkish lowercase", "çğıöşü", true},
	{"Turkish uppercase", "ÇĞİÖŞÜ", true},
	{"circumflex", "Hâlâ", true},
	{"apostrophe", "O'Brien", true},
	{"typographic apostrophe", "O’Brien", false},
	{"hyphen", "Jean-Luc", true},
	{"period and space", "M. Kemal", true},
	{"unusual but valid", "bypassallrules-sendeveryone", true},
	{"looks like SQL", "Robert'); DROP TABLE people", false},
	{"SQL words only", "Robert' DROP TABLE people", true},
	{"one character", "A", true},
	{"one multibyte character", "Ö", true},
	// At least one letter is required.
	{"only spaces", "   ", false},
	{"only a period", ".", false},
	{"only a hyphen", "-", false},
	{"only an apostrophe", "'", false},
	{"only punctuation", " .-' ", false},
	{"50 punctuation marks", strings.Repeat("-", 50), false},
	{"letter with a period", "A.", true},
	{"one letter among punctuation", " .-ş-. ", true},
	{"51 characters with one letter", "A" + strings.Repeat(".", 50), false},
	{"50 characters", strings.Repeat("a", 50), true},
	{"50 multibyte characters", strings.Repeat("ğ", 50), true},
	{"51 characters", strings.Repeat("a", 51), false},
	{"51 multibyte characters", strings.Repeat("ğ", 51), false},
	{"empty", "", false},
	{"digit", "Ali2", false},
	{"non-ASCII digit", "Ali٣", false},
	{"trailing newline", "Ali\n", false},
	{"leading newline", "\nAli", false},
	{"inner newline", "Ali\nVeli", false},
	{"carriage return", "Ali\r", false},
	{"tab", "Ali\tVeli", false},
	{"non-breaking space", "Ali\u00a0Veli", false},
	{"opening brace", "Ali{", false},
	{"template variable", "{{first_name}}", false},
	{"less-than", "<b", false},
	{"underscore", "a_b", false},
	{"backslash", `a\b`, false},
	{"multiplication sign", "a×b", false},
	{"division sign", "a÷b", false},
	{"combining dot", "i\u0307", false},
	{"Cyrillic", "Иван", false},
	{"emoji", "Ali🙂", false},
}
