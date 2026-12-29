package composer

// This file is the questions to the marketer and the answers that go back to the
// LLM.

// QuestionKind says what a question asks for. The LLM picks one of them and never
// writes a question itself.
type QuestionKind string

const (
	AskMeaning  QuestionKind = "meaning"     // which of several meanings
	AskPeriod   QuestionKind = "period"      // which time range
	AskAmount   QuestionKind = "amount"      // which limit
	AskCities   QuestionKind = "cities"      // which provinces
	AskConflict QuestionKind = "conflict"    // two parts exclude each other
	AskAudience QuestionKind = "no_audience" // the brief does not say who; no phrase
	AskWord     QuestionKind = "word"        // whether a word changes who is meant
)

// Asked is one question with the answers the LLM offers. Phrase is copied from
// what the marketer wrote.
type Asked struct {
	Kind    QuestionKind
	Phrase  string
	Options []string
}

// Text is the question as the marketer reads it.
func (q Asked) Text() string { return "" }

// Answer is an answered question. Typed: in the marketer's own words, not one of
// the options, which the LLM wrote.
type Answer struct {
	Question, Text string
	Typed          bool
}

// Source is what the marketer wrote: the brief and the typed answers, kept apart
// so that no number or word arises across two of them.
func Source(brief string, answers ...Answer) string { return brief }
