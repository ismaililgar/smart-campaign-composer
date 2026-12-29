package composer

// This file reads the questions and phrases of the LLM strictly: what it wrote is
// shown to the marketer, so nothing passes that could mislead there.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"campaign-composer/internal/content"
	"campaign-composer/internal/visible"
)

const (
	maxQuestions = 3
	maxOptions   = 4
	maxPhrase    = 60
	maxOption    = 300
)

// members reads an object that has no other keys than these. They are compared
// letter for letter, which decoding into a struct would not do.
func members(input json.RawMessage, keys ...string) (map[string]json.RawMessage, bool) {
	var values map[string]json.RawMessage
	if noRepeatedKey(input) != nil || json.Unmarshal(input, &values) != nil || values == nil {
		return nil, false
	}
	for key := range values {
		if !slices.Contains(keys, key) {
			return nil, false
		}
	}
	return values, true
}

// absent reports whether a key was left out or is null.
func absent(value json.RawMessage) bool { return value == nil || string(value) == "null" }

func oneSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

var (
	bracketedDot = regexp.MustCompile(`(?i)\s*[\[({]\s*(?:\.|nokta|dot)\s*[\])}]\s*`)
	spokenDot    = regexp.MustCompile(`(?i)\s+(?:nokta|dot)\s+(com|net|org|info|biz|xyz|tr)\b`)
)

// plainDots writes "sahte[.]com" and "sahte nokta com" as the address they stand for.
func plainDots(s string) string {
	return spokenDot.ReplaceAllString(bracketedDot.ReplaceAllString(s, "."), ".$1")
}

// unfit says why s may not be shown to the marketer, "" if it may. It quotes
// nothing of s.
func unfit(s string, limit int) string {
	switch {
	case strings.ContainsFunc(s, func(r rune) bool {
		return r == utf8.RuneError || unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp,
			unicode.Bidi_Control, unicode.Other_Default_Ignorable_Code_Point)
	}):
		return "holds a control, format, direction or invalid character; write it as plain text on one line"
	case !visible.Any(s):
		return "shows nothing; write it in visible characters"
	case utf8.RuneCountInString(s) > limit:
		return fmt.Sprintf("is too long: at most %d characters", limit)
	case strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) }):
		return "holds a letter of another alphabet; write it in Turkish letters"
	case content.HasLink(plainDots(s)):
		return "holds a link or an address, which is not allowed"
	case asksSecret(s):
		return "names a password, key, code, card or identity number, which may never be asked for"
	}
	return ""
}

// quotes reports whether phrase stands in text as whole words. A part of a word
// can say the opposite: "alışveriş yap" of "alışveriş yapmayan".
func quotes(text, phrase string) bool {
	inWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) }
	for from := 0; ; {
		at := strings.Index(text[from:], phrase)
		if at < 0 {
			return false
		}
		at += from
		before, _ := utf8.DecodeLastRuneInString(text[:at])
		after, size := utf8.DecodeRuneInString(text[at+len(phrase):])
		if (at == 0 || !inWord(before)) && (size == 0 || !inWord(after)) {
			return true
		}
		_, first := utf8.DecodeRuneInString(phrase)
		from = at + first
	}
}

// readPhrase reads whole words that must stand in one of texts, runs of spaces
// counting as one.
func readPhrase(value json.RawMessage, texts []string) (phrase, wrong string) {
	var s string
	if absent(value) || json.Unmarshal(value, &s) != nil {
		return "", "must be a string"
	}
	s = oneSpace(s)
	if wrong = unfit(s, maxPhrase); wrong != "" {
		return "", wrong
	}
	if !slices.ContainsFunc(texts, func(text string) bool { return quotes(oneSpace(text), s) }) {
		return "", "is not copied letter for letter, in whole words, from the brief or from an answer typed by the marketer"
	}
	return s, ""
}

// readQuestions reads the input of ask_clarification.
func readQuestions(input json.RawMessage, texts []string) (Result, string) {
	values, ok := members(input, "questions")
	var list []json.RawMessage
	if !ok || json.Unmarshal(values["questions"], &list) != nil || len(list) < 1 || len(list) > maxQuestions {
		return Result{}, fmt.Sprintf("The input must be an object with one list, questions, of 1 to %d questions.", maxQuestions)
	}
	result := Result{Kind: Question}
	seen := map[[2]string]bool{}
	for i, raw := range list {
		q, wrong := readQuestion(raw, texts)
		if wrong == "" {
			same := [2]string{string(q.Kind), lower(q.Phrase)}
			if seen[same] {
				wrong = "it repeats an earlier question"
			}
			seen[same] = true
		}
		if wrong != "" {
			return Result{}, fmt.Sprintf("Question %d: %s.", i+1, wrong)
		}
		result.Questions = append(result.Questions, q)
	}
	return result, ""
}

func readQuestion(input json.RawMessage, texts []string) (q Asked, wrong string) {
	values, ok := members(input, "kind", "phrase", "options")
	if !ok {
		return q, "it must be an object with kind, phrase and options and nothing else"
	}
	if json.Unmarshal(values["kind"], &q.Kind) != nil || !slices.Contains(questionKinds, q.Kind) {
		return q, "the kind is not one of the list"
	}
	switch {
	case q.Kind != AskAudience:
		if q.Phrase, wrong = readPhrase(values["phrase"], texts); wrong != "" {
			return q, "the phrase " + wrong
		}
	case !absent(values["phrase"]):
		return q, "the phrase must be null for no_audience"
	}
	var options []string
	if json.Unmarshal(values["options"], &options) != nil || len(options) < 2 || len(options) > maxOptions {
		return q, fmt.Sprintf("options must be a list of 2 to %d strings", maxOptions)
	}
	seen := map[string]bool{}
	for i, option := range options {
		option = strings.TrimSpace(option)
		if wrong = unfit(option, maxOption); wrong != "" {
			return q, fmt.Sprintf("option %d %s", i+1, wrong)
		}
		same := lower(oneSpace(option))
		if seen[same] {
			return q, "two options are the same"
		}
		seen[same] = true
		q.Options = append(q.Options, option)
	}
	return q, ""
}

// readUnsupported reads the input of report_unsupported.
func readUnsupported(input json.RawMessage, texts []string) (Result, string) {
	values, ok := members(input, "phrase")
	if !ok {
		return Result{}, "The input must be an object with one string, phrase."
	}
	phrase, wrong := readPhrase(values["phrase"], texts)
	if wrong != "" {
		return Result{}, "The phrase " + wrong + "."
	}
	return Result{Kind: Unsupported, Text: "“" + phrase + "” desteklenmiyor."}, ""
}

func lower(s string) string { return strings.ToLowerSpecial(unicode.TurkishCase, s) }
