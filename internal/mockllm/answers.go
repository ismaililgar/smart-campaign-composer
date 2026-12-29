package mockllm

// This file reads the answers of the marketer. A typed answer is understood only
// as an answer to its question: anything more in it, and it is asked again.

import (
	"regexp"
	"slices"
	"strings"
)

// clarification is an answered question as the first message holds it.
type clarification struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Source   string `json:"source"`
}

func (c clarification) typed() bool { return c.Source == "typed by the marketer" }

// whole takes the whole of an answer.
func whole(body string) *regexp.Regexp { return regexp.MustCompile(`^(?:` + body + `)$`) }

const notBoughtAnswer = `(?:(?:alisveris|siparis) )?(?:yapmayan|yapmamis|vermeyen|vermemis|almayan|almamis)(?:lar|ler)?(?: olan(?:lar)?)?`

var (
	periodAnswer    = whole(periodBody + `(?: olsun)?`)
	notBoughtPeriod = whole(periodBody + `(?: (?:hic )?` + notBoughtAnswer + `)?`)
	sinceAnswer     = whole(`(?:sepetten|(?:sepete )?(?:son )?(?:urun )?eklemesinden|(?:son kez )?sepete ekledikten) sonra ` + notBoughtAnswer)
	neverAnswer     = whole(`hic(?: bir zaman)? ` + notBoughtAnswer)
	allTimeAnswer   = whole(`tum zamanlar(?:da)?`)
	yesAnswer       = whole(`evet(?: , degistiriyor| degistiriyor)?|degistiriyor`)
	noAnswer        = whole(`hayir(?: , degistirmiyor| degistirmiyor)?|degistirmiyor`)
)

// done says again, after the period, what the people of a field did.
var done = map[string]*regexp.Regexp{
	"cart_added": whole(periodBody + ` sepet(?:ine|e) (?:urun )?(?:ekleyen|eklemis)` + plural),
	"purchased":  whole(periodBody + ` (?:(?:alisveris|siparis) (?:yapan|yapmis|veren|vermis)|satin (?:alan|almis))` + plural),
	"registered": whole(periodBody + ` (?:kayit|uye) (?:olan|olmus)` + plural),
}

// typedPeriodOf is the period of an answer about c, which may name the people
// again: "son 30 günde sepetine ürün ekleyenler".
func typedPeriodOf(c *condition, text string) (int, bool) {
	if days, ok := typedPeriod(text); ok {
		return days, true
	}
	field, _ := c.values["field"].(string)
	if re := done[field]; re != nil && c.values["operator"] == "in_last_days" {
		return daysOf(re, text)
	}
	return 0, false
}

// daysOf is the period of an answer that re takes as a whole.
func daysOf(re *regexp.Regexp, text string) (int, bool) {
	groups := re.FindStringSubmatch(text)
	if groups == nil {
		return 0, false
	}
	m := found{groups: map[string]string{}}
	for i, name := range re.SubexpNames() {
		if name != "" {
			m.groups[name] = groups[i]
		}
	}
	days, ok := period(m)
	return days, ok && days > 0
}

func typedPeriod(text string) (int, bool)    { return daysOf(periodAnswer, text) }
func typedNotBought(text string) (int, bool) { return daysOf(notBoughtPeriod, text) }

// settle applies the latest understood answer to q, and reports whether there
// was one.
func settle(q open, answers []clarification) bool {
	sentence := q.asked.Text()
	for _, a := range slices.Backward(answers) {
		if a.Question != sentence {
			continue
		}
		if !a.typed() {
			if i := slices.Index(q.asked.Options, a.Answer); i >= 0 {
				q.option(i)
				return true
			}
			continue
		}
		s := newScan(a.Answer)
		words := s.left
		for len(words) > 0 && (words[len(words)-1] == "." || words[len(words)-1] == "!") {
			words = words[:len(words)-1]
		}
		if q.typed(strings.Join(words, " ")) {
			return true
		}
	}
	return false
}
