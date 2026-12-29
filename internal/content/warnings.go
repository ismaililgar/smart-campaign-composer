package content

// This file finds what a text may hold but the marketer should look at: a true
// sentence can have it, so nothing here is refused.

import (
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// Words that give something away. Those of free say the same thing, so a brief
// with one of them or of oldFree allows any other. They are found by their
// beginning: an ending may follow.
const (
	free = `bizden|ikram|cabası|cabadan|masrafsız|karşılıksız|bedelsiz|beleş|` +
		`ücret +yok|ücreti +yok|ücret +alın|ücreti +alm`
	oldFree = `ücretsiz|bedava|hediye|armağan`
	// "yarın" is not "yarı" or "yarım".
	others = `yarı fiyat|yarı yarıya|yarım +fiyat|kupon|indirim|iade|faiz|vade +fark|` +
		`taksit|peşinat|çekiliş|ekstra|puan|bonus|cayma|garanti`
	wordStart = `(?:^|[^\p{L}])`
)

var (
	promised = regexp.MustCompile(wordStart + `(` + free + `|` + oldFree + `|` + others + `)\p{L}*`)
	isFree   = regexp.MustCompile(`^(?:` + free + `)$`)
	// boughtFromUs is what follows "bizden" where it says from whom was bought, as in
	// "bizden yaptığınız alışverişler". A sign between them starts something else.
	boughtFromUs = regexp.MustCompile(`^ +(?:\p{L}+ +)?(?:yaptığın|aldığın|verdiğin|ettiğin)`)
	givesFree    = regexp.MustCompile(wordStart + `(?:` + free + `|` + oldFree + `)`)
)

// oneLine turns every kind of space into a plain one, for words written apart.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, s)
}

// Warnings returns what the marketer should look at in texts that may be stored:
// a number the brief has only as a condition or in a word that may be no number,
// a promise the brief does not make, and a link or code of the brief that the SMS
// leaves out.
func Warnings(t Texts, on Channels, brief string, rule segment.Rule) []Problem {
	var conditions []figure
	if root, ok := rule.Root(); ok {
		conditions = figures(root)
	}
	source := read(brief)
	lowered := oneLine(lower(brief))
	givenFree := givesFree.MatchString(lowered)
	// What the brief takes off a price may be called a discount.
	discount := slices.ContainsFunc(source.numbers, func(n number) bool { return n.kind == "percent" || n.kind == "lira" })

	var warnings []Problem
	add := func(field, code, found, word string) {
		p := Problem{Field: field, Code: code, Found: found, Word: word}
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
		for _, n := range numbers(rest, false) {
			if onlyCondition(n, source.numbers, conditions) {
				add(f.name, "audience", n.written, "")
			}
			if word := source.onlyWord(n); word != "" {
				add(f.name, "word", n.written, word)
			}
		}
		// lower and oneLine keep the number of characters, so a place in low is one in
		// the text.
		low, text := oneLine(lower(f.text)), []rune(f.text)
		for _, m := range promised.FindAllStringSubmatchIndex(low, -1) {
			if strings.Contains(lowered, low[m[2]:m[3]]) {
				continue
			}
			if low[m[2]:m[1]] == "bizden" && boughtFromUs.MatchString(low[m[1]:]) {
				continue
			}
			if word := low[m[2]:m[3]]; givenFree && isFree.MatchString(word) || discount && word == "indirim" {
				continue
			}
			from := utf8.RuneCountInString(low[:m[2]])
			add(f.name, "promise", string(text[from:from+utf8.RuneCountInString(low[m[2]:m[1]])]), "")
		}
	}
	if on.SMS {
		for _, piece := range source.missing(t.SMS, brief) {
			add("sms", "missing", piece, "")
		}
	}
	return warnings
}

// onlyWord returns the word of the brief that n comes from, if the brief has n
// only in words that may be no number. Only a number in digits that is no
// percentage and no amount is looked at.
func (s source) onlyWord(n number) string {
	if n.word != "" || n.kind == "percent" || n.kind == "lira" {
		return ""
	}
	word := ""
	for _, b := range s.numbers {
		if !b.allows(n) {
			continue
		}
		if !b.doubtful(n) {
			return ""
		}
		if word == "" {
			word = b.word
		}
	}
	return word
}

// doubtful reports whether b, of a brief, may be no number where a text says n:
// "altı" right after an amount, or a word without a unit that is "altı" or "yüz"
// by itself or stands before another word than n does.
func (b number) doubtful(n number) bool {
	return b.under || b.word != "" && b.kind == "" && (b.alone || !sameWord(b.next, n.next))
}

// sameWord reports whether a and b are one word with other endings: one is the
// beginning of the other, or their first four letters agree.
func sameWord(a, b string) bool {
	x, y := []rune(a), []rune(b)
	same := 0
	for same < len(x) && same < len(y) && x[same] == y[same] {
		same++
	}
	return same > 0 && (same == min(len(x), len(y)) || same >= 4)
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
