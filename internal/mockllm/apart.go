package mockllm

// This file reads a period that stands apart from its condition.

import (
	"regexp"
	"slices"
)

// What the marketer offers.
var offerWord = regexp.MustCompile(`^(?:indirim|kampanya|kupon|firsat|teklif|hediye|promosyon|kargo|bedava|ucretsiz|puan|cek|%|yuzde)`)

// In brackets, or last after a comma: anything beside it, as in "son 5 gün
// geçerli", makes it something else.
var apartPattern = regexp.MustCompile(` (?:\( ` + periodBody + ` \) |, ` + periodBody + ` (?:[.!] )?$)`)

// apart gives such a period to the only condition that lacks one. With none or
// several it stays unexplained.
func apart(s *scan, all []*condition) bool {
	var lacking []*condition
	for _, c := range all {
		_, has := c.values["last_days"]
		if c.values["field"] == "purchased" && c.values["operator"] == "not_in_last_days" && hasCart(all) {
			continue // what it means is asked
		}
		switch field := c.values["field"]; {
		case c.noPeriod:
			lacking = append(lacking, c)
		case !has && (field == "order_count" || field == "total_spent"):
			return true // it may be meant for the total as well
		}
	}
	if len(lacking) != 1 {
		return true
	}
	fine := true
	for _, m := range s.take(apartPattern, "#") {
		// "müşterilere kampanya, son 2 gün" may be how long the offer lasts.
		if slices.ContainsFunc(s.words[:m.first], func(w token) bool { return offerWord.MatchString(w.f) }) {
			return false
		}
		days, ok := period(m)
		lacking[0].values["last_days"], lacking[0].noPeriod = days, false
		fine = fine && ok
	}
	return fine
}

func hasCart(all []*condition) bool {
	return slices.ContainsFunc(all, func(c *condition) bool { return c.values["field"] == "cart_added" })
}
