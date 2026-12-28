package content

// This file reads the numbers of a text, in digits and in Turkish words, so that
// "yüzde otuz" and "%30" are the same promise.

import (
	"math/big"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// number is one number of a text.
type number struct {
	value   string // the same for every way of writing it
	kind    string // percent, lira, a unit such as gün, or empty
	written string // as it stands in the text, with what gives its kind

	word  string // of a number in words: those words as they stand, without the kind
	alone bool   // "altı" or "yüz" by itself, each of which is another word too
	next  string // the word right after it, in lower case; empty before punctuation
	under bool   // its first word is "altı" right after an amount in lira: "under"
}

var (
	// A number character of another kind, as ９０, ٩٠, ½ or ①, is a number too. It
	// is compared as written: one that the brief does not have is refused.
	token = regexp.MustCompile(`\d+(?:[.,]\d+)*|[^\P{N}0-9]+|\p{L}+(?:['’]\p{L}+)?|[%₺]|[^\s\p{N}\p{L}%₺]+`)
	// 5.000 or 5.000,50 or 250,50: a point separates thousands, a comma decimals.
	turkish = regexp.MustCompile(`^(?:\d{1,3}(?:\.\d{3})+|\d+)(?:,\d+)?$`)
	liraly  = regexp.MustCompile(`^(?:tl|lira)(?:lik|lık|ye|ya|yi|yı|den|dan|de|da|e|a|i|ı)?$`)
	// A unit with the endings it takes, so that "2 ayakkabı" is no number of months.
	unit = regexp.MustCompile(`^(gün|saat|hafta|ay|kat|puan|taksit)` +
		`(?:lüğüne|liğine|lığına|luğuna|lük|lik|lık|luk|ler|lar|den|dan|ten|tan|de|da|te|ta|dir|dır|dür|dur|tir|tır|` +
		`li|lı|lu|lü|le|la|ki|in|ın|ün|un|e|a|i|ı|ü|u|y|n)*$`)
	dashes = regexp.MustCompile(`^[\p{Pd}\x{2212}]+$`)
	ending = regexp.MustCompile(`(?:lik|lık|luk|lük|ye|ya|e|a)$`)
)

var ones = map[string]int64{"bir": 1, "iki": 2, "üç": 3, "dört": 4, "beş": 5, "altı": 6, "yedi": 7, "sekiz": 8,
	"dokuz": 9, "on": 10, "yirmi": 20, "otuz": 30, "kırk": 40, "elli": 50, "altmış": 60, "yetmiş": 70,
	"seksen": 80, "doksan": 90}

var thousands = map[string]int64{"bin": 1_000, "milyon": 1_000_000, "milyar": 1_000_000_000}

// numberWord reports whether w is a part of a number written in words.
func numberWord(w string) bool { return ones[w] > 0 || w == "yüz" || thousands[w] > 0 }

// spelled is the value of the words of one number.
func spelled(words []string) int64 {
	var total, part int64
	for _, w := range words {
		switch {
		case w == "yüz":
			part = max(part, 1) * 100
		case thousands[w] > 0:
			total += max(part, 1) * thousands[w]
			part = 0
		default:
			part += ones[w]
		}
	}
	return total + part
}

// isHalf reports whether w is "buçuk", which adds a half to the number before it.
func isHalf(w string) bool { return ending.ReplaceAllString(w, "") == "buçuk" }

// withHalf is value and a half more. What is no plain number, as a date, stays
// another value than it was.
func withHalf(value string) string {
	r, ok := new(big.Rat).SetString(value)
	if !ok {
		return value + "½"
	}
	return r.Add(r, big.NewRat(1, 2)).RatString()
}

// longestPart is more than the bytes of any number word with an ending.
const longestPart = 16

// joined splits a word such as "yüzdeelli" or "ellibin" into its number words.
// It is nil unless the whole word is two or more of them; the last one may have
// an ending. No number word begins another, so there is only one way to split.
func joined(word string) []string {
	var parts []string
	rest, percent := strings.CutPrefix(word, "yüzde")
	// "yüzde" is one word, not "yüz" with an ending.
	if percent {
		if rest == "" {
			return nil
		}
		parts = []string{"yüzde"}
	}
	for rest != "" {
		// Only a short rest can be one word with an ending: looking at every rest of
		// a long word would take far too long.
		if len(rest) <= longestPart && (numberWord(rest) || numberWord(ending.ReplaceAllString(rest, "")) || isHalf(rest)) {
			parts = append(parts, rest)
			break
		}
		next := ""
		for _, set := range []map[string]int64{ones, thousands, {"yüz": 100}} {
			for w := range set {
				if strings.HasPrefix(rest, w) {
					next = w
				}
			}
		}
		if next == "" {
			return nil
		}
		parts, rest = append(parts, next), rest[len(next):]
	}
	if len(parts) < 2 {
		return nil
	}
	return parts
}

// tokens returns the pieces of s in lower case, without a suffix after an
// apostrophe, and where each is. The words of a joined number share a place.
func tokens(s string) (texts []string, at [][]int) {
	for _, t := range token.FindAllStringIndex(s, -1) {
		text := lower(s[t[0]:t[1]])
		if cut := strings.IndexAny(text, "'’ʼ"); cut > 0 {
			text = text[:cut]
		}
		// "yüzde-elli" says what "yüzde elli" says.
		if n := len(texts); n > 0 && texts[n-1] == "yüzde" && dashes.MatchString(text) {
			continue
		}
		parts := joined(text)
		if parts == nil {
			parts = []string{text}
		}
		for _, part := range parts {
			texts, at = append(texts, part), append(at, t)
		}
	}
	return texts, at
}

// value is the form in which numbers written in digits are compared. Anything
// else, such as a date, stays as written.
func value(digits string, times int64) string {
	if !turkish.MatchString(digits) {
		return digits
	}
	plain := strings.Replace(strings.ReplaceAll(digits, ".", ""), ",", ".", 1)
	if trimmed := strings.TrimLeft(plain, "0"); trimmed != "" && trimmed[0] != '.' {
		plain = trimmed
	} else {
		plain = "0" + trimmed
	}
	r, ok := new(big.Rat).SetString(plain)
	if !ok {
		return digits
	}
	return r.Mul(r, big.NewRat(times, 1)).RatString()
}

// numbers returns every number in digits of s, and those in words that stand
// with a percent sign, an amount or a unit: "bir tıkla" is no number. With
// bareWords it returns the other numbers in words too, except a "bir" alone,
// which is mostly "a".
func numbers(s string, bareWords bool) []number {
	texts, at := tokens(s)
	is := func(i int, words ...string) bool { return i >= 0 && i < len(texts) && slices.Contains(words, texts[i]) }
	digits := func(i int) bool {
		if i < 0 || i >= len(texts) {
			return false
		}
		first, _ := utf8.DecodeRuneInString(texts[i])
		return unicode.IsNumber(first)
	}

	// sticks reports whether the sign at i, right after a number, belongs to it.
	// Before another number it goes with the one it touches; between two spaces "₺"
	// stays and "%" goes on.
	sticks := func(i int) bool {
		if !digits(i+1) || at[i-1][1] == at[i][0] {
			return true
		}
		return at[i][1] != at[i+1][0] && texts[i] == "₺"
	}

	var list []number
	before := -1      // the last token of the number before
	afterAmount := -1 // the token right after the last amount in lira
	for i := 0; i < len(texts); i++ {
		n := number{}
		end := i + 1 // the token after the number
		inWords := !digits(i)
		// A sign that belongs to the number before, as in "500₺ 3 gün", is not read
		// for this one too.
		percentBefore := i-1 > before && is(i-1, "%", "yüzde")
		liraBefore := i-1 > before && is(i-1, "₺")
		switch {
		case !inWords:
			times := int64(1)
			if end < len(texts) && thousands[texts[end]] > 0 {
				times, end = thousands[texts[end]], end+1
			}
			n.value = value(texts[i], times)
		case numberWord(texts[i]) || percentBefore && numberWord(ending.ReplaceAllString(texts[i], "")):
			var words []string
			for end = i; end < len(texts) && numberWord(texts[end]); end++ {
				words = append(words, texts[end])
			}
			if end < len(texts) && percentBefore {
				if stem := ending.ReplaceAllString(texts[end], ""); stem != texts[end] && numberWord(stem) {
					words, end = append(words, stem), end+1
				}
			}
			n.value = big.NewInt(spelled(words)).String()
		default:
			continue
		}

		if end < len(texts) && isHalf(texts[end]) {
			n.value, end = withHalf(n.value), end+1
			// "üç buçuk milyon".
			if end < len(texts) && thousands[texts[end]] > 0 {
				if r, ok := new(big.Rat).SetString(n.value); ok {
					n.value, end = r.Mul(r, big.NewRat(thousands[texts[end]], 1)).RatString(), end+1
				}
			}
		}

		first, last := i, end-1
		switch {
		case percentBefore:
			n.kind, first = "percent", i-1
		case is(end, "%") && sticks(end):
			n.kind, last = "percent", end
		case liraBefore:
			n.kind, first = "lira", i-1
		case is(end, "₺") && sticks(end) || end < len(texts) && liraly.MatchString(texts[end]):
			n.kind, last = "lira", end
		case end < len(texts):
			if found := unit.FindStringSubmatch(texts[end]); found != nil {
				n.kind, last = found[1], end
			}
		}
		before = last
		// "bir gün" and "bir hafta" count nothing.
		oneOfAUnit := end == i+1 && texts[i] == "bir" && n.kind != "percent" && n.kind != "lira"
		loneBir := end == i+1 && texts[i] == "bir"
		if !inWords || n.kind != "" && !oneOfAUnit || bareWords && n.kind == "" && !loneBir {
			n.written = s[at[first][0]:at[last][1]]
			if inWords {
				n.word = s[at[i][0]:at[end-1][1]]
				n.alone = end == i+1 && (texts[i] == "altı" || texts[i] == "yüz")
				n.under = i == afterAmount && texts[i] == "altı"
			}
			if after := last + 1; after < len(texts) {
				if r, _ := utf8.DecodeRuneInString(texts[after]); unicode.IsLetter(r) {
					n.next = texts[after]
				}
			}
			list = append(list, n)
			if n.kind == "lira" {
				afterAmount = last + 1
			}
		}
		i = end - 1
	}
	return list
}
