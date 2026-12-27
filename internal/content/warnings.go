package content

// This file finds what a text may hold but the marketer should look at: a true
// sentence can have it, so nothing here is refused.

import (
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// promised are words that give something away, with their endings. "yarın" is
// not one of them.
var promised = regexp.MustCompile(`(?:^|[^\p{L}])(ücretsiz|bedava|hediye|armağan|yarı fiyat|yarı yarıya)\p{L}*`)

// Warnings returns what the marketer should look at in texts that may be stored:
// a number the brief has only as a condition, a promise the brief does not make,
// and a link or code of the brief that the SMS leaves out.
func Warnings(t Texts, on Channels, brief string, rule segment.Rule) []Problem {
	var conditions []figure
	if root, ok := rule.Root(); ok {
		conditions = figures(root)
	}
	source := read(brief)
	lowered := lower(brief)

	var warnings []Problem
	add := func(field, code, found string) {
		p := Problem{Field: field, Code: code, Found: found}
		if !slices.Contains(warnings, p) {
			warnings = append(warnings, p)
		}
	}
	for _, f := range fields(t, on) {
		if !f.on {
			continue
		}
		rest := marked.Replace(f.text)
		rest = take(rest, links(rest), func(string) {})
		rest = take(rest, codes(rest), func(string) {})
		for _, n := range numbers(rest) {
			if onlyCondition(n, source.numbers, conditions) {
				add(f.name, "audience", n.written)
			}
		}
		// lower keeps the number of characters, so a place in it is one in the text.
		low, text := lower(f.text), []rune(f.text)
		for _, m := range promised.FindAllStringSubmatchIndex(low, -1) {
			if strings.Contains(lowered, low[m[2]:m[3]]) {
				continue
			}
			from := utf8.RuneCountInString(low[:m[2]])
			add(f.name, "promise", string(text[from:from+utf8.RuneCountInString(low[m[2]:m[1]])]))
		}
	}
	if on.SMS {
		for _, piece := range source.missing(t.SMS, brief) {
			add("sms", "missing", piece)
		}
	}
	return warnings
}

// missing returns the links and codes of the brief that text does not hold.
func (s source) missing(text, brief string) []string {
	var missing, there []string
	rest := marked.Replace(text)
	rest = take(rest, links(rest), func(link string) { there = append(there, link) })
	for _, link := range s.links {
		if !slices.ContainsFunc(there, sameLink(link)) {
			missing = append(missing, link)
		}
	}
	there = there[:0]
	for _, w := range words(rest) {
		there = append(there, w.text)
	}
	unlinked := take(brief, links(brief), func(string) {})
	take(unlinked, codes(unlinked), func(code string) {
		if !slices.Contains(there, code) {
			missing = append(missing, code)
		}
	})
	return missing
}

// figure is a number that a condition of the rule holds, with the kinds it may
// be written with.
type figure struct {
	value string
	kinds []string
}

func figures(n segment.Node) []figure {
	var list []figure
	plain := func(v int, kinds ...string) {
		list = append(list, figure{strconv.Itoa(v), append(kinds, "")})
	}
	days := func(v int) {
		plain(v, "gün")
		if v%7 == 0 {
			plain(v/7, "hafta")
		}
		if v%30 == 0 {
			plain(v/30, "ay")
		}
	}
	dates := func(all ...*calendar.Date) {
		for _, d := range all {
			if d != nil {
				plain(d.Day)
				plain(d.Year)
			}
		}
	}
	switch c := n.(type) {
	case segment.Group:
		for _, child := range c.Children {
			list = append(list, figures(child)...)
		}
	case segment.Condition:
		switch v := c.Value.(type) {
		case segment.Number:
			switch {
			case c.Field == segment.TotalSpent || c.Field == segment.LargestOrder:
				list = append(list, figure{big.NewRat(int64(v), 100).RatString(), []string{"lira", ""}})
			case c.Field == segment.OrderCount || c.Field == segment.CartCount:
				plain(int(v))
			default:
				days(int(v))
			}
		case segment.DateRange:
			dates(v.From, v.To)
		case calendar.Date:
			dates(&v)
		}
		if c.LastDays != nil {
			days(*c.LastDays)
		}
		if c.Dates != nil {
			dates(c.Dates.From, c.Dates.To)
		}
	}
	return list
}

// onlyCondition reports whether n is a number of a condition and the brief has
// it no more often than the rule does.
func onlyCondition(n number, brief []number, conditions []figure) bool {
	var kinds []string
	uses := 0
	for _, f := range conditions {
		if f.value == n.value && (n.kind == "" || slices.Contains(f.kinds, n.kind)) {
			uses++
			kinds = append(kinds, f.kinds...)
		}
	}
	written := 0
	for _, b := range brief {
		if b.value == n.value && slices.Contains(kinds, b.kind) {
			written++
		}
	}
	return uses > 0 && written <= uses
}
