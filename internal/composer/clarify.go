package composer

// This file is the questions to the marketer and the answers that go back to the
// LLM.

import "strings"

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

var questionKinds = []QuestionKind{AskMeaning, AskPeriod, AskAmount, AskCities, AskConflict, AskAudience, AskWord}

// sentences are the questions of each kind, with %s for the phrase.
var sentences = map[QuestionKind]string{
	AskMeaning:  "“%s” ile hangisini kastediyorsunuz?",
	AskPeriod:   "“%s” için hangi zaman aralığı geçerli?",
	AskAmount:   "“%s” için sınır ne olmalı?",
	AskCities:   "“%s” ile hangi şehirleri kastediyorsunuz?",
	AskConflict: "“%s” birbiriyle çelişiyor; hangisi geçerli?",
	AskAudience: "Mesaj kimlere gitsin?",
	AskWord:     "“%s” mesajı kimin alacağını değiştiriyor mu?",
}

// Asked is one question with the answers the LLM offers. Phrase is copied from
// what the marketer wrote.
type Asked struct {
	Kind    QuestionKind
	Phrase  string
	Options []string
}

// Text is the question as the marketer reads it.
func (q Asked) Text() string { return strings.Replace(sentences[q.Kind], "%s", q.Phrase, 1) }

// Answer is an answered question. Typed: in the marketer's own words, not one of
// the options, which the LLM wrote.
type Answer struct {
	Question, Text string
	Typed          bool
}

// written is the brief and the typed answers, each by itself.
func written(brief string, answers []Answer) []string {
	texts := []string{brief}
	for _, a := range answers {
		if a.Typed {
			texts = append(texts, a.Text)
		}
	}
	return texts
}

// Source is what the marketer wrote: the brief and the typed answers, kept apart
// so that no number or word arises across two of them.
func Source(brief string, answers ...Answer) string {
	return strings.Join(written(brief, answers), "\n;\n")
}

// clarification is an answer as the LLM gets it: data beside the brief.
type clarification struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Source   string `json:"source"`
}

// addClarifications puts the answers, if there are any, into the first message.
func addClarifications(message map[string]any, answers []Answer) {
	if len(answers) == 0 {
		return
	}
	list := make([]clarification, len(answers))
	for i, a := range answers {
		source := "option chosen by the marketer"
		if a.Typed {
			source = "typed by the marketer"
		}
		list[i] = clarification{a.Question, a.Text, source}
	}
	message["clarifications"] = list
}
