package content

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"campaign-composer/internal/visible"
)

// Every known variable is read as one mark of its own: what stands next to it is
// then judged as if a value stood there, so that {{first_name}}.com is a link.
var (
	marked   = strings.NewReplacer("{{first_name}}", "\uE001", "{{last_name}}", "\uE002", "{{city}}", "\uE003")
	unmarked = strings.NewReplacer("\uE001", "{{first_name}}", "\uE002", "{{last_name}}", "\uE003", "{{city}}")
)

// field is one text of a campaign, with whether its channel is on.
type field struct {
	name, text string
	on         bool
}

func fields(t Texts, on Channels) []field {
	return []field{{"sms", t.SMS, on.SMS}, {"subject", t.Subject, on.Email}, {"body", t.Body, on.Email}}
}

// Check returns the reasons why t may not be stored; none if it may.
func Check(t Texts, on Channels, brief string) []Problem {
	source := read(brief)
	var problems []Problem
	for _, f := range fields(t, on) {
		add := func(code, found string) {
			problems = append(problems, Problem{Field: f.name, Code: code, Found: unmarked.Replace(found)})
		}
		switch {
		case !f.on:
			if f.text != "" {
				add("channel", "")
			}
		case !visible.Any(f.text):
			add("empty", "")
		case utf8.RuneCountInString(f.text) > MaxTemplate:
			add("size", "")
		default:
			if strings.ContainsFunc(f.text, func(r rune) bool { return forbidden(r, f.name == "body") }) {
				add("character", "")
			}
			source.check(f.text, add)
		}
	}
	return problems
}

// TooLong names the first text above MaxTemplate, on any channel, or none.
func TooLong(t Texts) string {
	for _, f := range fields(t, Channels{}) {
		if utf8.RuneCountInString(f.text) > MaxTemplate {
			return f.name
		}
	}
	return ""
}

// forbidden reports whether r may not be in a text: it is not seen, or it changes
// how the rest is shown. Only the body has lines.
func forbidden(r rune, body bool) bool {
	if body && (r == '\n' || r == '\r') {
		return false
	}
	return unicode.In(r, unicode.Cc, unicode.Cf) || r == '\u2028' || r == '\u2029' || r == utf8.RuneError
}

// source is what a brief allows a text to hold.
type source struct {
	links, codes []string
	numbers      []number
}

func read(brief string) source {
	var s source
	rest := take(brief, links(brief), func(link string) { s.links = append(s.links, link) })
	// Any word of the brief may be a code; only what reads as one is no number.
	for _, w := range words(rest) {
		s.codes = append(s.codes, w.text)
	}
	rest = take(rest, codes(rest), func(string) {})
	// What the brief says in words, "iki halı", a text may say in digits.
	s.numbers = numbers(rest, true)
	return s
}

// check reports what text holds that the brief does not allow. Each kind of
// piece is taken out before the next kind is looked for.
func (s source) check(text string, add func(code, found string)) {
	rest := marked.Replace(text)
	rest = take(rest, braces.FindAllStringIndex(rest, -1), func(piece string) { add("variable", piece) })
	rest = take(rest, links(rest), func(link string) {
		// A link made with a variable is another one for every person.
		if strings.ContainsAny(link, "\uE001\uE002\uE003") || !slices.ContainsFunc(s.links, sameLink(link)) {
			add("link", link)
		}
	})
	rest = take(rest, codes(rest), func(code string) {
		if !slices.Contains(s.codes, code) {
			add("code", code)
		}
	})
	for _, n := range numbers(rest, false) {
		if !s.allows(n) {
			add("number", n.written)
		}
	}
}

// allows reports whether the brief has n.
func (s source) allows(n number) bool {
	return slices.ContainsFunc(s.numbers, func(b number) bool { return b.allows(n) })
}

// allows reports whether b, of a brief, lets a text hold n: the same value of the
// same kind. A bare number may be any number of the brief that is no percentage
// and no amount.
func (b number) allows(n number) bool {
	bare := n.kind == "" && b.kind != "percent" && b.kind != "lira"
	return b.value == n.value && (bare || b.kind == n.kind)
}

// take hands every span of s to found and returns s with the spans blanked out,
// at the same places.
func take(s string, spans [][]int, found func(string)) string {
	rest := []byte(s)
	for _, span := range spans {
		found(s[span[0]:span[1]])
		for i := span[0]; i < span[1]; i++ {
			rest[i] = ' '
		}
	}
	return string(rest)
}
