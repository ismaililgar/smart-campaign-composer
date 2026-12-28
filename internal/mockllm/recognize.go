package mockllm

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"campaign-composer/internal/person"
)

// reading is what the mock understood of a brief.
type reading struct {
	conditions []map[string]any // in the order of the brief, without id and parent
	everyone   bool             // said outright, without any condition
	ambiguous  bool             // "did not shop" after a cart, without its own period
}

func lower(s string) string { return strings.ToLowerSpecial(unicode.TurkishCase, s) }

// words writes brief in lower case with one space around every word and
// punctuation mark. A point or comma between digits belongs to the number.
func words(brief string) string {
	runes := []rune(strings.NewReplacer("’", "'", "‘", "'").Replace(lower(brief)))
	var b strings.Builder
	for i, r := range runes {
		between := i > 0 && i+1 < len(runes) && unicode.IsDigit(runes[i-1]) && unicode.IsDigit(runes[i+1])
		if strings.ContainsRune(`.,;:!?()"“”«»…`, r) && !((r == '.' || r == ',') && between) {
			b.WriteString(" " + string(r) + " ")
			continue
		}
		b.WriteRune(r)
	}
	return " " + strings.Join(strings.Fields(b.String()), " ") + " "
}

// harmless are the words that change neither who is targeted nor how: whatever
// is left of a brief must be one of them.
var harmless = strings.Fields(`. , ! ? : " “ ” « » … §
	müşteriler müşterilere müşterilerimize kullanıcılar kullanıcılara kullanıcılarımıza kişiler kişilere
	yaşayan yaşayanlar yaşayanlara oturan oturanlar oturanlara olan olanlara ve ama
	indirim indirimi kuponu kampanya kampanyası hatırlatma hatırlatması mesaj mesajı
	gönder gönderin gönderelim yolla samimi kısa sade resmi bir olsun`)

var provinces = func() map[string]string {
	m := map[string]string{}
	for _, name := range person.Provinces {
		m[lower(name)] = name
	}
	return m
}()

const (
	days       = `son (\d+) günde`
	comparison = `(en az|en fazla|tam)`
	people     = `(?:lara|lere)?`
)

var province = func() string {
	names := make([]string, 0, len(provinces))
	for name := range provinces {
		names = append(names, regexp.QuoteMeta(name))
	}
	slices.Sort(names)
	return `(` + strings.Join(names, "|") + `)(?:'?(?:da|de|ta|te)(?:ki(?:ler|lere|lerimize)?)?)?`
}()

// Every pattern stands between spaces; its first group is what it takes.
func pattern(body string) *regexp.Regexp { return regexp.MustCompile(` (` + body + `) `) }

var (
	countPattern = pattern(`(?:` + days + ` )?` + comparison +
		` (\d+) (?:(?:kez|defa|adet) )?(?:sipariş veren|sipariş vermiş|alışveriş yapan)` + people)
	spendPattern = pattern(`(?:toplam(?:da)? )?(?:` + days + ` )?(?:toplam(?:da)? )?` + comparison +
		` ([0-9.,]+) (?:tl|lira) (?:harcayan|harcama yapan|alışveriş yapan)` + people)
	cartPattern     = pattern(days + ` (?:sepetine|sepete) (?:ürün )?(ekleyen|eklemeyen|ekleyip)` + people)
	purchasePattern = pattern(days + ` (alışveriş yapan|alışveriş yapmayan|sipariş veren|sipariş vermeyen)` + people)
	cityPattern     = pattern(province + `(?: (?:, |veya |ya da |ve )` + province + `)*`)
	everyonePattern = pattern(`herkese|(?:tüm|bütün) (?:müşterilere|müşterilerimize|kullanıcılara|kullanıcılarımıza|kişilere)`)
	discountPattern = pattern(`(?:% ?|yüzde )[0-9]{1,3}(?:'?(?:lik|lük|luk|lık))? indirim`)
	unbounded       = regexp.MustCompile(`^ (?:(?:ama|fakat|ancak|ve|,) )?(alışveriş yapmayan` + people + `) `)
	oneProvince     = regexp.MustCompile(`^` + province + `$`)
	liras           = regexp.MustCompile(`^([0-9]{1,3}(?:\.[0-9]{3})+|[0-9]+)(,[0-9]{1,2})?$`)
)

var operators = map[string]string{"en az": "gte", "en fazla": "lte", "tam": "eq"}

// text is a brief whose recognized parts are blanked out as they are taken.
type text struct{ s string }

// match is one taken part: where it starts, where it ends and its groups.
type match struct {
	at, end int
	groups  []string
}

// take returns every match of re and blanks it out.
func (t *text) take(re *regexp.Regexp) []match {
	var matches []match
	for {
		found := re.FindStringSubmatchIndex(t.s)
		if found == nil {
			return matches
		}
		m := match{at: found[2], end: found[3]}
		for i := 4; i < len(found); i += 2 {
			group := ""
			if found[i] >= 0 {
				group = t.s[found[i]:found[i+1]]
			}
			m.groups = append(m.groups, group)
		}
		m.groups = append(m.groups, t.s[m.at:m.end])
		t.blank(m.at, m.end)
		matches = append(matches, m)
	}
}

func (t *text) blank(from, to int) {
	t.s = t.s[:from] + strings.Repeat("#", to-from) + t.s[to:]
}

// recognize reads a brief. ok is false unless every word of it was understood.
func recognize(brief string) (read reading, ok bool) {
	rest, _, _, once := extract(brief)
	t := &text{words(rest)}
	type placed struct {
		at        int
		condition map[string]any
	}
	var found []placed
	// once: no kind of phrase appears twice.
	each := func(re *regexp.Regexp, build func(match) (map[string]any, bool)) []match {
		matches := t.take(re)
		once = once && len(matches) <= 1
		for _, m := range matches {
			condition, fits := build(m)
			once = once && fits
			found = append(found, placed{m.at, condition})
		}
		return matches
	}

	each(countPattern, func(m match) (map[string]any, bool) {
		c := map[string]any{"field": "order_count", "operator": operators[m.groups[1]]}
		n, err := strconv.Atoi(m.groups[2])
		c["number"] = n
		return c, period(c, m.groups[0]) && err == nil && n <= 1_000_000
	})
	each(spendPattern, func(m match) (map[string]any, bool) {
		c := map[string]any{"field": "total_spent", "operator": operators[m.groups[1]]}
		parts := liras.FindStringSubmatch(m.groups[2])
		if parts == nil {
			return c, false
		}
		amount := strings.ReplaceAll(parts[1], ".", "") + strings.Replace(parts[2], ",", ".", 1)
		n, err := strconv.ParseFloat(amount, 64)
		c["amount_tl"] = json.Number(amount)
		return c, period(c, m.groups[0]) && err == nil && n <= 100_000_000
	})
	carts := each(cartPattern, func(m match) (map[string]any, bool) {
		c := map[string]any{"field": "cart_added", "operator": "in_last_days"}
		if m.groups[1] == "eklemeyen" {
			c["operator"] = "not_in_last_days"
		}
		return c, period(c, m.groups[0])
	})
	for _, cart := range carts {
		if at := unbounded.FindStringSubmatchIndex(t.s[cart.end:]); at != nil {
			t.blank(cart.end, cart.end+at[3])
			read.ambiguous = true
		}
	}
	each(purchasePattern, func(m match) (map[string]any, bool) {
		c := map[string]any{"field": "purchased", "operator": "in_last_days"}
		if strings.HasSuffix(m.groups[1], "mayan") || strings.HasSuffix(m.groups[1], "meyen") {
			c["operator"] = "not_in_last_days"
		}
		return c, period(c, m.groups[0])
	})
	each(cityPattern, func(m match) (map[string]any, bool) {
		var cities []string
		for _, word := range strings.Fields(m.groups[len(m.groups)-1]) {
			if name := oneProvince.FindStringSubmatch(word); name != nil {
				if slices.Contains(cities, provinces[name[1]]) {
					return nil, false
				}
				cities = append(cities, provinces[name[1]])
			}
		}
		return map[string]any{"field": "city", "operator": "in", "cities": cities}, true
	})
	everyone := t.take(everyonePattern)
	discounts := t.take(discountPattern)

	for _, word := range strings.Fields(t.s) {
		if strings.Trim(word, "#") != "" && !slices.Contains(harmless, word) {
			return reading{}, false
		}
	}
	for _, m := range everyone {
		once = once && (len(found) == 0 || describes(t.s[:m.at]))
	}
	slices.SortFunc(found, func(a, b placed) int { return a.at - b.at })
	dated := false // a condition before has a period
	for _, p := range found {
		// A total without a period after one may be meant to share it.
		total := p.condition["field"] == "order_count" || p.condition["field"] == "total_spent"
		_, own := p.condition["last_days"]
		once = once && !(total && !own && dated)
		dated = dated || own
		read.conditions = append(read.conditions, p.condition)
	}
	read.everyone = len(found) == 0 && len(everyone) > 0
	audience := len(found) > 0 || read.everyone
	return read, once && len(discounts) <= 1 && len(everyone) <= 1 && audience
}

// describes reports whether a condition stands right before an everyone phrase,
// which is then the noun it describes. Anywhere else beside a condition,
// everyone is an audience of its own.
func describes(before string) bool {
	words := strings.Fields(before)
	for len(words) > 0 && slices.Contains([]string{"yaşayan", "oturan", "olan"}, words[len(words)-1]) {
		words = words[:len(words)-1]
	}
	return len(words) > 0 && strings.HasSuffix(words[len(words)-1], "#")
}

// period sets last_days of c from the number of days, if the phrase had one.
// It is false for a number out of range.
func period(c map[string]any, written string) bool {
	if written == "" {
		return true
	}
	n, err := strconv.Atoi(written)
	c["last_days"] = n
	return err == nil && n >= 1 && n <= 3650
}

var (
	linkPattern = regexp.MustCompile(`^(?:(?i:https?://|www\.)\S+|` +
		`(?:[A-Za-z0-9-]+\.)+(?:com\.tr|net\.tr|org\.tr|com|net|org|io|co|shop|store|app|biz|info|tr)(?:/\S*)?)$`)
	// "BAHAR25 koduyla" or "kod: BAHAR25"; the group is the code.
	codePattern = regexp.MustCompile(`(?:^|\s)(?:([\p{L}\p{N}]{3,20}) (?i:koduyla)|(?i:kod|kodu):\s*([\p{L}\p{N}]{3,20}))(?:$|[\s.,;!?])`)
)

// isCode tells a code from a word before "koduyla": it has a digit or is written
// in capitals, and has a letter.
func isCode(s string) bool {
	return strings.ContainsFunc(s, unicode.IsLetter) &&
		(strings.ContainsFunc(s, unicode.IsDigit) || !strings.ContainsFunc(s, unicode.IsLower))
}

// extract takes the link and the discount code out of brief, leaving a mark in
// their places. once is false if there is more than one of either.
func extract(brief string) (rest, link, code string, once bool) {
	once = true
	parts := strings.Fields(brief)
	for i, part := range parts {
		bare := strings.TrimRight(part, ".,;:!?")
		if !linkPattern.MatchString(bare) {
			continue
		}
		once = once && link == ""
		link = bare
		parts[i] = "§ " + part[len(bare):]
	}
	rest = strings.Join(parts, " ")
	for _, found := range codePattern.FindAllStringSubmatch(rest, -1) {
		written := found[1] + found[2]
		if !isCode(written) {
			continue
		}
		once = once && code == ""
		code = written
		rest = strings.Replace(rest, strings.TrimRight(strings.TrimSpace(found[0]), ".,;!?"), "§", 1)
	}
	return rest, link, code, once
}
