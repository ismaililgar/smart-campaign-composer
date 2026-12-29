package httpapi

// This file takes the answers to the questions about a brief, and turns rounds
// into what the screen and the LLM get.

import (
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/db"
	"campaign-composer/internal/visible"
)

const maxAnswer = 500 // characters

type questionsView struct {
	Round int            `json:"round"`
	Items []questionView `json:"items"`
}

type questionView struct {
	Text    string   `json:"text"`
	Options []string `json:"options"`
}

type answeredView struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Typed    bool   `json:"typed"`
}

type settingView struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	Default bool   `json:"default"`
}

// openRound is the questions that wait for an answer, or nil.
func openRound(c db.Campaign) *questionsView {
	if c.State != db.Question || len(c.Rounds) == 0 {
		return nil
	}
	last := c.Rounds[len(c.Rounds)-1]
	if last.Answers != nil {
		return nil
	}
	open := &questionsView{Round: last.Number}
	for _, q := range last.Questions {
		open.Items = append(open.Items, questionView(q))
	}
	return open
}

// answersOf is the answered questions in order, with the words of a chosen
// option.
func answersOf(rounds []db.Round) []composer.Answer {
	var answers []composer.Answer
	for _, round := range rounds {
		for i, a := range round.Answers {
			q := round.Questions[i]
			answer := composer.Answer{Question: q.Text, Text: a.Text, Typed: a.Option == 0}
			if !answer.Typed {
				answer.Text = q.Options[a.Option-1]
			}
			answers = append(answers, answer)
		}
	}
	return answers
}

func answeredOf(rounds []db.Round) []answeredView {
	var views []answeredView
	for _, a := range answersOf(rounds) {
		views = append(views, answeredView{Question: a.Question, Answer: a.Text, Typed: a.Typed})
	}
	return views
}

// asked is the questions of the LLM as they are stored and shown.
func asked(questions []composer.Asked) []db.Asked {
	var stored []db.Asked
	for _, q := range questions {
		stored = append(stored, db.Asked{Text: q.Text(), Options: q.Options})
	}
	return stored
}

// settingsOf says which channels, tone and language the texts get, and which of
// them are defaults.
func settingsOf(c db.Campaign) []settingView {
	channels := "SMS ve e-posta"
	switch {
	case !c.Channels.Email:
		channels = "SMS"
	case !c.Channels.SMS:
		channels = "E-posta"
	}
	tone := "nötr ve kısa"
	if c.Stated.Tone != "" {
		tone = "“" + c.Stated.Tone + "”"
	}
	return []settingView{
		{Name: "Kanal", Value: channels, Default: !c.Stated.Channels && c.Channels.SMS && c.Channels.Email},
		{Name: "Ton", Value: tone, Default: c.Stated.Tone == ""},
		{Name: "Dil", Value: "Türkçe", Default: !c.Stated.Turkish},
	}
}

var (
	apiKey = regexp.MustCompile(`sk-[A-Za-z0-9_-]{20}`)
	// digitGroups is a run of digits, with what may separate the groups of a card between them.
	digitGroups = regexp.MustCompile(`[0-9]+(?:[\s\p{Zs}\p{Pd}./_]+[0-9]+)*`)
	digits      = regexp.MustCompile(`[0-9]+`)

	// date is 2026-01-09, 09.01.2026 or 09/01/2026.
	date = regexp.MustCompile(strings.NewReplacer("Y", `(?:19|20)[0-9]{2}`,
		"M", `(?:1[0-2]|0?[1-9])`, "D", `(?:3[01]|[12][0-9]|0?[1-9])`).Replace(`Y-M-D|D\.M\.Y|D/M/Y`))
)

// withoutDates takes the dates out of text: together their digits can pass for a
// card number. A date with a digit right before or after it is none.
func withoutDates(text string) string {
	digit := func(i int) bool { return i >= 0 && i < len(text) && text[i] >= '0' && text[i] <= '9' }
	var out strings.Builder
	kept := 0
	for _, at := range date.FindAllStringIndex(text, -1) {
		if digit(at[0]-1) || digit(at[1]) {
			continue
		}
		out.WriteString(text[kept:at[0]])
		out.WriteByte('|') // so that what stood around it does not join
		kept = at[1]
	}
	out.WriteString(text[kept:])
	return out.String()
}

// holdsSecret reports whether text holds an API key or a card number. Characters
// that show nothing do not hide one.
func holdsSecret(text string) bool {
	text = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, text)
	if apiKey.MatchString(text) {
		return true
	}
	for _, run := range digitGroups.FindAllString(withoutDates(text), -1) {
		// Any whole groups, so that a number beside a card does not hide it.
		groups := digits.FindAllString(run, -1)
		for i := range groups {
			number := ""
			for _, group := range groups[i:] {
				number += group
				if len(number) > 19 {
					break
				}
				if len(number) >= 13 && luhn(number) {
					return true
				}
			}
		}
	}
	return false
}

// luhn is the check digit rule of card numbers.
func luhn(number string) bool {
	sum := 0
	for i := range len(number) {
		d := int(number[len(number)-1-i] - '0')
		if i%2 == 1 {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return sum%10 == 0
}

const (
	answersDoNotFit = "Cevaplar sorulara uymuyor."
	oneOfBoth       = "Her soru için bir seçenek seçin ya da cevabınızı yazın."
)

// readAnswers reads and checks the answers of a request. If they cannot be
// taken, it returns the status and what the screen says.
func readAnswers(w http.ResponseWriter, r *http.Request) (round int, answers []db.Answer, status int, message string) {
	var body struct {
		Round   int `json:"round"`
		Answers []struct {
			Option *int    `json:"option"`
			Text   *string `json:"text"`
		} `json:"answers"`
	}
	if status, message = readJSON(w, r, &body); message != "" {
		return 0, nil, status, message
	}
	bad := func(message string) (int, []db.Answer, int, string) {
		return 0, nil, http.StatusBadRequest, message
	}
	if body.Round < 1 {
		return bad(unreadable)
	}
	if len(body.Answers) == 0 {
		return bad(answersDoNotFit)
	}
	for _, a := range body.Answers {
		switch {
		case (a.Option == nil) == (a.Text == nil):
			return bad(oneOfBoth)
		case a.Option != nil && *a.Option < 1:
			return bad(answersDoNotFit)
		case a.Option != nil:
			answers = append(answers, db.Answer{Option: *a.Option})
			continue
		}
		// As a brief is checked, and before anything is stored or sent.
		switch text := *a.Text; {
		case strings.ContainsAny(text, "\x00\ufffd"):
			return bad("Cevap geçersiz bir karakter içeriyor.")
		case !visible.Any(text):
			return bad("Cevap boş olamaz.")
		case utf8.RuneCountInString(text) > maxAnswer:
			return bad("Cevap en fazla 500 karakter olabilir.")
		case holdsSecret(text):
			return bad("Cevaba API anahtarı ya da kart numarası yazmayın.")
		default:
			answers = append(answers, db.Answer{Text: text})
		}
	}
	return body.Round, answers, 0, ""
}

func (c *Campaigns) answer(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	round, answers, status, message := readAnswers(w, r)
	if message != "" {
		writeError(w, status, message)
		return
	}
	ctx, cancel := detached(r)
	defer cancel()
	campaign, started, err := c.store.AnswerQuestions(ctx, n, round, answers)
	switch {
	case errors.Is(err, db.ErrNoCampaign):
		writeError(w, http.StatusNotFound, noCampaign)
	case errors.Is(err, db.ErrBadAnswers):
		writeError(w, http.StatusBadRequest, answersDoNotFit)
	case errors.Is(err, db.ErrNoQuestion):
		writeError(w, http.StatusConflict, "Bu soru artık açık değil.")
	case errors.Is(err, db.ErrOtherAnswers):
		writeError(w, http.StatusConflict, "Bu sorular başka cevaplarla yanıtlanmış.")
	case err != nil:
		log.Print(err)
		writeError(w, http.StatusInternalServerError, "Cevaplar kaydedilemedi.")
	case !started:
		writeJSON(w, http.StatusOK, map[string]int64{"id": campaign.ID})
	default:
		c.prepare(campaign)
		writeJSON(w, http.StatusAccepted, map[string]int64{"id": campaign.ID})
	}
}
