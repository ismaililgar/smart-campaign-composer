package mockllm

// This file puts together what was read: a rule, questions, or why neither.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/llm"
)

const (
	maxQuestions = 3
	maxOption    = 300
)

var (
	linkPattern = regexp.MustCompile(`^(?:(?i:https?://|www\.)\S+|` +
		`(?:[A-Za-z0-9-]+\.)+(?:com\.tr|net\.tr|org\.tr|com|net|org|io|co|shop|store|app|biz|info|tr)(?:/\S*)?)$`)
	everyonePattern = pattern(`herkese|(?:tum|butun|kayitli) (?:musterilere|musterilerimize|kullanicilara|` +
		`kullanicilarimiza|uyelere|uyelerimize|kisilere|herkese)`)
	twoLists = pattern(`bir de`) // "also": not one audience
)

var couponWords = []string{"kod", "kodu", "kodunu", "kupon", "kuponu", "ceki"}

// isCode tells a code from a word before "koduyla": it has a digit or is written
// in capitals, and has a letter.
func isCode(s string) bool {
	n := len([]rune(s))
	return n >= 3 && n <= 20 &&
		!strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) &&
		strings.ContainsFunc(s, unicode.IsLetter) &&
		(strings.ContainsFunc(s, unicode.IsDigit) || !strings.ContainsFunc(s, unicode.IsLower))
}

// linkAndCode takes the link and the discount code, as written. once is false if
// there is more than one of either.
func linkAndCode(s *scan) (link, code string, once bool) {
	var links, codes []string
	for i := range s.words {
		written := s.quote(i, i)
		switch {
		case linkPattern.MatchString(written):
			links = append(links, written)
		case isCode(written) && (s.is(i+1, []string{"koduyla"}) || strings.ContainsFunc(written, unicode.IsDigit) &&
			!strings.ContainsFunc(written, unicode.IsLower) && (s.is(i+1, couponWords) || s.is(i-1, couponWords)) ||
			s.is(i-1, []string{":"}) && s.is(i-2, []string{"kod", "kodu"})):
			codes = append(codes, written)
			if s.is(i-1, []string{":"}) {
				s.left[i-1], s.left[i-2] = "§", "§"
			}
		default:
			continue
		}
		s.left[i] = "§"
	}
	once = len(links) <= 1 && len(codes) <= 1
	return strings.Join(links[:min(len(links), 1)], ""), strings.Join(codes[:min(len(codes), 1)], ""), once
}

// items is the input of propose_segment for conditions that must all hold.
func items(all []*condition) json.RawMessage {
	list := []map[string]any{}
	if len(all) > 0 {
		list = append(list, map[string]any{"id": "g", "parent": nil, "connective": "and"})
	}
	for i, c := range all {
		item := map[string]any{"id": fmt.Sprintf("c%d", i+1), "parent": "g"}
		for key, value := range c.values {
			item[key] = value
		}
		list = append(list, item)
	}
	raw, err := json.Marshal(map[string]any{"everyone": len(all) == 0, "items": list})
	if err != nil {
		panic(err) // strings and numbers only
	}
	return raw
}

// severalLists reports whether a condition follows the end of an audience, as in
// "müşterilere ve ... yapanlara": that may mean both lists, not their overlap.
func severalLists(s *scan, all []*condition) bool {
	if len(s.take(twoLists, "bir")) > 0 {
		return true
	}
	for i, word := range s.words {
		ends := pluralWord.MatchString(word.f) && (s.left[i] == "#" || s.left[i] == "@" || audienceNoun.MatchString(word.f))
		if ends && slices.ContainsFunc(all, func(c *condition) bool {
			inside := slices.ContainsFunc(all, func(o *condition) bool { return o.first <= i && i < o.last })
			return c.first > i && !inside
		}) {
			return true
		}
	}
	return false
}

// madeWith reports whether a condition may go on from the words before it, as in
// "indirim koduyla alışveriş yapan", which says how they bought.
func madeWith(s *scan, all []*condition) bool {
	return slices.ContainsFunc(all, func(c *condition) bool {
		i := c.first - 1
		for i >= 0 && s.left[i] == "@" {
			i--
		}
		return s.is(i, []string{"koduyla"}) || s.is(i, []string{"ile"}) && i > 0 && s.left[i-1] != "@"
	})
}

// questions are what the conditions leave open. fine is false if they contradict
// each other.
func questions(s *scan, all []*condition) (asked []open, out []*condition, fine bool) {
	slices.SortFunc(all, func(a, b *condition) int { return a.first - b.first })
	cart, carts := 0, 0
	fields := map[any]int{}
	for _, c := range all {
		if c.values["field"] == "cart_added" {
			carts++
			cart, _ = c.values["last_days"].(int)
		}
	}
	shared := 0 // the period of the latest condition before
	left := []*condition{}
	for _, c := range all {
		field := c.values["field"]
		fields[field]++
		days, has := c.values["last_days"].(int)
		total := field == "order_count" || field == "total_spent"
		switch {
		case field == "purchased" && c.noPeriod && carts > 0 && c.values["operator"] == "not_in_last_days":
			phrase := c.phrase
			c.values = map[string]any{}
			asked = append(asked, meaningQuestion(c, phrase, cart))
		case c.noPeriod:
			asked = append(asked, periodQuestion(c))
		case total && !has && shared > 0:
			asked = append(asked, sharedQuestion(c, shared))
		}
		if has {
			shared = days
		}
		if c.left {
			left = append(left, c)
		}
		out = append(out, c)
	}
	fine = fields["purchased"]+fields["purchased_after_last_cart"] <= 1
	for _, n := range fields {
		fine = fine && n <= 1
	}
	// What was left in the cart was not bought: said elsewhere, or asked.
	for _, c := range left {
		said := false
		for _, o := range all {
			switch o.values["field"] {
			case "purchased", nil:
				said = true
				fine = fine && o.values["operator"] != "in_last_days"
			case "purchased_after_last_cart":
				said = true
			}
		}
		if !said {
			bought := &condition{first: c.first, last: c.last, values: map[string]any{}, phrase: c.phrase}
			asked = append(asked, meaningQuestion(bought, c.phrase, cart))
			out = append(out, bought)
		}
	}
	return asked, out, fine
}

// contradicts reports whether "never ordered" stands beside something bought,
// whether the brief or an answer says so.
func contradicts(all []*condition) bool {
	never := slices.ContainsFunc(all, func(c *condition) bool {
		return c.values["field"] == "order_count" && c.values["operator"] == "eq" && c.values["number"] == 0
	})
	return never && slices.ContainsFunc(all, func(c *condition) bool {
		switch operator := c.values["operator"]; c.values["field"] {
		case "purchased":
			return operator == "in_last_days"
		case "total_spent":
			return operator == "gt" || (operator == "gte" || operator == "eq") && c.values["amount_tl"] != json.Number("0")
		}
		return false
	})
}

// quoteOfPeople takes the text of the message in quotation marks. may is true for
// one that may say who is meant, with the word that does.
func quoteOfPeople(s *scan) (word string, may bool) {
	for _, m := range s.take(quotedText, "§") {
		// Words in quotes before the people describe them.
		if i := m.last + 1; i < len(s.words) && audienceNoun.MatchString(s.words[i].f) {
			return s.quote(m.first, m.last), true
		}
		for i := m.first; i <= m.last; i++ {
			if !strings.ContainsAny(s.words[i].f, marks) && s.words[i].f != "'" && s.decides(i) || oneProvince.MatchString(s.words[i].f) {
				return s.quote(i, i), true
			}
		}
	}
	return "", false
}

// read answers a brief with the answers given so far.
func read(brief string, answers []clarification) (llm.Response, error) {
	s := newScan(brief)
	_, _, once := linkAndCode(s)
	for i, word := range s.left {
		if unsupportedWord.MatchString(word) {
			return call(composer.ReportUnsupported, map[string]string{"phrase": s.quote(i, i)})
		}
	}
	if word, may := quoteOfPeople(s); may {
		return llm.Response{}, llm.NotRecognized{Word: word}
	}
	all, fine := conditions(s)
	fine = apart(s, all) && fine
	if slices.ContainsFunc(all, func(c *condition) bool { return c.values["field"] == "registered" }) {
		s.take(newMembers, "#")
	}
	everyone := s.take(everyonePattern, "#")
	set, saidOnce := message(s)
	aside(s)
	several := severalLists(s, all) || madeWith(s, all)

	unknown := s.unknown()
	for _, i := range unknown {
		if s.decides(i) {
			return llm.Response{}, llm.NotRecognized{Word: s.quote(i, i)}
		}
	}
	asked, all, consistent := questions(s, all)
	// Beside a condition, "everyone" may only be the noun it describes.
	for _, m := range everyone {
		at := m.first - 1
		for at >= 0 && s.is(at, []string{"yasayan", "oturan", "olan", "yasayip", "oturup", "olup"}) {
			at--
		}
		if len(all) > 0 && (at < 0 || s.left[at] != "#" && s.left[at] != "@") {
			fine = false
		}
	}
	audience := len(all) > 0 || len(everyone) > 0
	if !once || !fine || !saidOnce || !consistent || several || !audience || len(everyone) > 1 {
		return llm.Response{}, llm.ErrNotRecognized
	}

	stop := "" // the word that the marketer says changes the audience
	if len(unknown) > 0 {
		understood, ok := described(all)
		if !ok || len([]rune(understood)) > maxOption-20 {
			return llm.Response{}, llm.NotRecognized{Word: s.quote(unknown[0], unknown[0])}
		}
		seen := map[string]bool{}
		for _, i := range unknown {
			word := s.quote(i, i)
			if !seen[s.words[i].f] {
				asked = append(asked, wordQuestion(i, word, understood, func() { stop = word }))
			}
			seen[s.words[i].f] = true
		}
	}
	slices.SortStableFunc(asked, func(a, b open) int { return a.at - b.at })
	var still []map[string]any
	for _, q := range asked {
		if !settle(q, answers) {
			still = append(still, map[string]any{"kind": q.asked.Kind, "phrase": q.asked.Phrase, "options": q.asked.Options})
		}
	}
	switch {
	case stop != "":
		return llm.Response{}, llm.NotRecognized{Word: stop}
	case len(still) > maxQuestions && len(unknown) > 0:
		return llm.Response{}, llm.NotRecognized{Word: s.quote(unknown[0], unknown[0])}
	case len(still) > maxQuestions:
		return llm.Response{}, llm.ErrNotRecognized
	}
	// A value no rule can hold is never asked around, nor is a rule for nobody.
	if _, ok := described(all); !ok || contradicts(all) {
		return llm.Response{}, llm.ErrNotRecognized
	}
	if len(still) > 0 {
		return call(composer.AskClarification, map[string]any{"questions": still})
	}
	var rule map[string]any
	if err := json.Unmarshal(items(all), &rule); err != nil {
		return llm.Response{}, fmt.Errorf("mock: %w", err)
	}
	rule["channels"], rule["language"], rule["tone"] = set.channels, set.language, set.tone
	return call(composer.ProposeSegment, rule)
}
