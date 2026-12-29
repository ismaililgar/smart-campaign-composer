package mockllm

// This file says which questions a brief leaves open and what answers them.

import (
	"fmt"
	"strings"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/segment"
)

// open is a question with what an answer to it does. option and typed report
// whether the answer was understood.
type open struct {
	at     int // the word it is about
	asked  composer.Asked
	option func(int)
	typed  func(string) bool // of the folded answer
}

var periodOptions = []int{7, 30, 90}

func inLast(days int) string { return fmt.Sprintf("Son %d günde", days) }

// periodQuestion asks for the period that c lacks.
func periodQuestion(c *condition) open {
	q := open{at: c.first, asked: composer.Asked{Kind: composer.AskPeriod, Phrase: c.phrase}}
	for _, days := range periodOptions {
		q.asked.Options = append(q.asked.Options, inLast(days))
	}
	q.option = func(i int) { c.values["last_days"] = periodOptions[i] }
	q.typed = func(text string) bool {
		days, ok := typedPeriodOf(c, text)
		if ok {
			c.values["last_days"] = days
		}
		return ok
	}
	return q
}

// meaningQuestion asks what "did not buy" means beside a cart; it fills c, a
// condition without a period of its own.
func meaningQuestion(c *condition, phrase string, days int) open {
	if days == 0 {
		days = 30
	}
	set := func(field, operator, key string, value int) {
		c.values = map[string]any{"field": field, "operator": operator}
		if key != "" {
			c.values[key] = value
		}
	}
	notWithin := func(n int) { set("purchased", "not_in_last_days", "last_days", n) }
	since := func() { set("purchased_after_last_cart", "no", "", 0) }
	return open{
		at: c.first,
		asked: composer.Asked{Kind: composer.AskMeaning, Phrase: phrase, Options: []string{
			inLast(days) + " hiç alışveriş yapmadı",
			"Sepete son eklemesinden sonra alışveriş yapmadı",
		}},
		option: func(i int) {
			if i == 0 {
				notWithin(days)
			} else {
				since()
			}
		},
		typed: func(text string) bool {
			if n, ok := typedNotBought(text); ok {
				notWithin(n)
			} else if sinceAnswer.MatchString(text) {
				since()
			} else if neverAnswer.MatchString(text) {
				set("order_count", "eq", "number", 0)
			} else {
				return false
			}
			return true
		},
	}
}

// sharedQuestion asks whether a total without a period shares the one before it.
func sharedQuestion(c *condition, days int) open {
	share := func(n int) { c.values["last_days"] = n }
	return open{
		at:    c.first,
		asked: composer.Asked{Kind: composer.AskPeriod, Phrase: c.phrase, Options: []string{inLast(days), "Tüm zamanlarda"}},
		option: func(i int) {
			if i == 0 {
				share(days)
			}
		},
		typed: func(text string) bool {
			if n, ok := typedPeriod(text); ok {
				share(n)
				return true
			}
			return allTimeAnswer.MatchString(text)
		},
	}
}

// wordQuestion asks about a word the mock does not know, showing what it did
// understand. changes is set if the word changes who is meant.
func wordQuestion(at int, word, understood string, changes func()) open {
	return open{
		at: at,
		asked: composer.Asked{Kind: composer.AskWord, Phrase: word, Options: []string{
			"Hayır. Alıcılar: " + understood,
			"Evet, kimin alacağını değiştiriyor",
		}},
		option: func(i int) {
			if i == 1 {
				changes()
			}
		},
		typed: func(text string) bool {
			if yesAnswer.MatchString(text) {
				changes()
				return true
			}
			return noAnswer.MatchString(text)
		},
	}
}

// described are the conditions in the words of the rule; ok is false if one of
// them cannot be in a rule.
func described(all []*condition) (string, bool) {
	if len(all) == 0 {
		return "Herkes", true
	}
	var texts []string
	for _, c := range all {
		_, days := c.values["last_days"]
		if c.values["field"] == nil || c.noPeriod && !days {
			texts = append(texts, "“"+c.phrase+"” (sorulacak)")
			continue
		}
		rule, problems := composer.ParseRule(items([]*condition{c}))
		root, has := rule.Root()
		if len(problems) > 0 || !has || root.Connective != segment.And {
			return "", false
		}
		texts = append(texts, rule.Describe().Children[0].Text)
	}
	return strings.Join(texts, "; "), true
}
