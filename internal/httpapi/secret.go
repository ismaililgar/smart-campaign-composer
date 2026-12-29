package httpapi

// This file finds API keys and card numbers in what the marketer types. A brief
// is masked before it is stored or sent to the LLM, an answer is refused.

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	cardMask = "[kart numarası gizlendi]"
	keyMask  = "[API anahtarı gizlendi]"
)

var (
	// The first group is the key; what is before it is not. A key may stand right
	// after a word, but "desk-lambasi-..." in a link is none: after a letter,
	// "sk-" needs a known beginning or a long piece without a dash.
	apiKey = regexp.MustCompile(`(sk-(?:ant|proj|svcacct|admin|or)-[A-Za-z0-9_-]{10,}|sk-[A-Za-z0-9]{20,}[A-Za-z0-9_-]*|` +
		`(?:sk|rk|pk)_(?:live|test)_[A-Za-z0-9]{10,}|(?:AKIA|ASIA)[A-Z0-9]{16}|AIza[A-Za-z0-9_-]{35}|` +
		`gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{20,}|xox[abeprs]-[A-Za-z0-9-]{10,})|` +
		`(?:^|[^\p{L}\p{N}])(sk-[A-Za-z0-9_-]{20,})`)

	// digitGroups is a run of digits, with what may separate the groups of a card between them.
	digitGroups = regexp.MustCompile(`[0-9]+(?:(?:[\s\p{Zs}\p{Pd}./_]+|[^\p{L}\p{N}]{1,3})[0-9]+)*`)
	digits      = regexp.MustCompile(`[0-9]+`)
	plainGap    = regexp.MustCompile(`^[\s\p{Zs}\p{Pd}./_]+$`)
	// cardShape is how cards are printed, for groups with other signs between
	// them: "7, 14, 30, 60" is a list.
	cardShape = regexp.MustCompile(`^(?:4 4 4 [1-4]|4 4 4 4 [1-3]|4 6 [45])$`)

	// date is 2026-01-09, 09.01.2026 or 09/01/2026.
	date = regexp.MustCompile(strings.NewReplacer("Y", `(?:19|20)[0-9]{2}`,
		"M", `(?:1[0-2]|0?[1-9])`, "D", `(?:3[01]|[12][0-9]|0?[1-9])`).Replace(`Y-M-D|D\.M\.Y|D/M/Y`))
	// amount is 1.000 or 1.250.000; the groups of a card have more digits.
	amount = regexp.MustCompile(`[0-9]{1,3}(?:\.[0-9]{3})+`)
)

// secret is where a key or a card number stands in a text.
type secret struct {
	from, to int
	mask     string
}

// secrets are the API keys and card numbers of text, in their order.
// Characters that show nothing do not hide one.
func secrets(text string) (all []secret) {
	var shown strings.Builder
	var at, end []int // where the character of each byte of shown starts and ends in text
	for i, r := range text {
		if unicode.Is(unicode.Cf, r) {
			continue
		}
		size := shown.Len()
		shown.WriteRune(plain(r))
		for range shown.Len() - size {
			at, end = append(at, i), append(end, i+utf8.RuneLen(r))
		}
	}
	add := func(from, to int, mask string) {
		all = append(all, secret{at[from], end[to-1], mask})
	}
	clean := []byte(shown.String())
	for _, m := range apiKey.FindAllSubmatchIndex(clean, -1) {
		from, to := m[2], m[3]
		if from < 0 {
			from, to = m[4], m[5]
		}
		add(from, to, keyMask)
		fill(clean, from, to)
	}
	// The digits of two dates or of some amounts can pass for a card number. One
	// with a digit right before or after it is neither.
	digit := func(i int) bool { return i >= 0 && i < len(clean) && clean[i] >= '0' && clean[i] <= '9' }
	for _, harmless := range []*regexp.Regexp{date, amount} {
		for _, m := range harmless.FindAllIndex(slices.Clone(clean), -1) {
			if !digit(m[0]-1) && !digit(m[1]) {
				fill(clean, m[0], m[1])
			}
		}
	}
	for _, run := range digitGroups.FindAllIndex(clean, -1) {
		groups := digits.FindAllIndex(clean[run[0]:run[1]], -1)
		for i := 0; i < len(groups); i++ {
			last := card(clean[run[0]:run[1]], groups[i:])
			if last >= 0 {
				add(run[0]+groups[i][0], run[0]+groups[i+last][1], cardMask)
				i += last
			}
		}
	}
	slices.SortFunc(all, func(a, b secret) int { return a.from - b.from })
	return all
}

// plain is the ASCII character that r stands for: a digit of any script, or a
// letter or sign of full width. Any other r stays.
func plain(r rune) rune {
	switch {
	case r < utf8.RuneSelf:
	case r >= '！' && r <= '～':
		return r - '！' + '!'
	case unicode.Is(unicode.Nd, r):
		// Unicode has the digits of a script in a row from 0 to 9, and the table
		// starts each of its ranges at a 0.
		for _, in := range unicode.Nd.R16 {
			if r >= rune(in.Lo) && r <= rune(in.Hi) {
				return '0' + (r-rune(in.Lo))%10
			}
		}
		for _, in := range unicode.Nd.R32 {
			if r >= rune(in.Lo) && r <= rune(in.Hi) {
				return '0' + (r-rune(in.Lo))%10
			}
		}
	}
	return r
}

func fill(text []byte, from, to int) {
	for i := from; i < to; i++ {
		text[i] = 'x'
	}
}

// card returns the last of the groups that, from the first on, make a card
// number, and -1 without one. Whole groups, so that a number beside a card does
// not hide it; the longest, so that nothing of it stays.
func card(run []byte, groups [][]int) int {
	last, number, plain := -1, "", true
	var shape []string
	for i, g := range groups {
		if i > 0 {
			plain = plain && plainGap.Match(run[groups[i-1][1]:g[0]])
		}
		number += string(run[g[0]:g[1]])
		if len(number) > 19 {
			break
		}
		shape = append(shape, string(rune('0'+min(g[1]-g[0], 9))))
		if len(number) >= 13 && luhn(number) && (plain || cardShape.MatchString(strings.Join(shape, " "))) {
			last = i
		}
	}
	return last
}

// holdsSecret reports whether text holds an API key or a card number.
func holdsSecret(text string) bool { return len(secrets(text)) > 0 }

// masked is text with every API key and card number replaced.
func masked(text string) string {
	var out strings.Builder
	kept := 0
	for _, s := range secrets(text) {
		out.WriteString(text[kept:s.from])
		out.WriteString(s.mask)
		kept = s.to
	}
	out.WriteString(text[kept:])
	return out.String()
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
