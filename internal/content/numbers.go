package content

// This file reads the numbers of a text, in digits and in Turkish words, so that
// "yüzde otuz" and "%30" are the same promise.

import (
	"math/big"
	"regexp"
	"slices"
	"strings"
)

// number is one number of a text.
type number struct {
	value   string // the same for every way of writing it
	kind    string // percent, lira, a unit such as gün, or empty
	written string // as it stands in the text, with what gives its kind
}

var (
	token = regexp.MustCompile(`\d+(?:[.,]\d+)*|\p{L}+(?:['’]\p{L}+)?|[%₺]|[^\s\d\p{L}%₺]+`)
	// 5.000 or 5.000,50 or 250,50: a point separates thousands, a comma decimals.
	turkish = regexp.MustCompile(`^(?:\d{1,3}(?:\.\d{3})+|\d+)(?:,\d+)?$`)
	liraly  = regexp.MustCompile(`^(?:tl|lira)(?:lik|lık|ye|ya|yi|yı|den|dan|de|da|e|a|i|ı)?$`)
	// A unit with the endings it takes, so that "2 ayakkabı" is no number of months.
	unit = regexp.MustCompile(`^(gün|saat|hafta|ay|kat|puan|taksit)` +
		`(?:lüğüne|liğine|lığına|luğuna|lük|lik|lık|luk|ler|lar|den|dan|ten|tan|de|da|te|ta|dir|dır|dür|dur|tir|tır|` +
		`li|lı|lu|lü|le|la|ki|in|ın|ün|un|e|a|i|ı|ü|u|y|n)*$`)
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
// with a percent sign, an amount or a unit: "bir tıkla" is no number.
func numbers(s string) []number {
	at := token.FindAllStringIndex(s, -1)
	texts := make([]string, len(at)) // in lower case, without a suffix after an apostrophe
	for i, t := range at {
		texts[i] = lower(s[t[0]:t[1]])
		if cut := strings.IndexAny(texts[i], "'’"); cut > 0 {
			texts[i] = texts[i][:cut]
		}
	}
	is := func(i int, words ...string) bool { return i >= 0 && i < len(texts) && slices.Contains(words, texts[i]) }
	digits := func(i int) bool { return i >= 0 && i < len(texts) && texts[i][0] >= '0' && texts[i][0] <= '9' }

	var list []number
	for i := 0; i < len(texts); i++ {
		n := number{}
		end := i + 1 // the token after the number
		inWords := !digits(i)
		percentBefore := is(i-1, "%", "yüzde")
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

		first, last := i, end-1
		switch {
		case percentBefore:
			n.kind, first = "percent", i-1
		case is(end, "%") && !digits(end+1):
			n.kind, last = "percent", end
		case is(i-1, "₺"):
			n.kind, first = "lira", i-1
		case end < len(texts) && (texts[end] == "₺" || liraly.MatchString(texts[end])):
			n.kind, last = "lira", end
		case end < len(texts):
			if found := unit.FindStringSubmatch(texts[end]); found != nil {
				n.kind, last = found[1], end
			}
		}
		// "bir gün" and "bir hafta" count nothing.
		oneOfAUnit := end == i+1 && texts[i] == "bir" && n.kind != "percent" && n.kind != "lira"
		if !inWords || n.kind != "" && !oneOfAUnit {
			n.written = s[at[first][0]:at[last][1]]
			list = append(list, n)
		}
		i = end - 1
	}
	return list
}
