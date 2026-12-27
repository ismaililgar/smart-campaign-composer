package content

// This file finds the pieces of a text that must come from the brief or from a
// closed list: variables, links and codes.

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// braces is what is left of braces once the known variables are marked.
var braces = regexp.MustCompile(`\{\{[^{}]*\}\}|\{+[^{}\s]*\}*|\}+`)

// word is a piece of a text between spaces, without the punctuation around it.
type word struct {
	text     string
	from, to int
	colon    bool // a colon or = follows it
}

var (
	spaced = regexp.MustCompile(`[^\s\p{Z}]+`)
	// A Turkish suffix after an apostrophe is not part of a link or a code.
	suffix = regexp.MustCompile(`['’ʼ]\p{L}{1,6}$`)
)

const (
	opening = `([{<"'“‘«…-.,;:!?`
	closing = `)]}>"'”’»…-.,;:!?=`
)

func words(s string) []word {
	var list []word
	for _, at := range spaced.FindAllStringIndex(s, -1) {
		raw := s[at[0]:at[1]]
		left := strings.TrimLeft(raw, opening)
		from := at[0] + len(raw) - len(left)
		text := suffix.ReplaceAllString(strings.TrimRight(left, closing), "")
		if text != "" {
			after := s[from+len(text) : at[1]]
			list = append(list, word{text, from, from + len(text), strings.ContainsAny(after, ":=")})
		}
	}
	return list
}

// A letter here is also the mark of a variable.
const letter = `[\p{L}\x{E001}-\x{E003}]`

var linkPattern = regexp.MustCompile(`(?i)://|^www\.|.@.` +
	// a name, a dot and an ending, as in shop.com; also the dots a browser reads as one
	`|[\p{N}_\-\x{E001}-\x{E003}\p{L}][.。．｡](?:\p{L}{2}|[\x{E001}-\x{E003}])` +
	`|\d{1,3}(?:\.\d{1,3}){3}`)

// links returns where the links and addresses of s are.
func links(s string) [][]int {
	var spans [][]int
	for _, w := range words(s) {
		if linkPattern.MatchString(w.text) {
			spans = append(spans, []int{w.from, w.to})
		}
	}
	return spans
}

// sameLink compares with link letter for letter; only the scheme may be left out
// on one side.
func sameLink(link string) func(string) bool {
	bare := func(s string) string { return strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://") }
	return func(other string) bool {
		return link == other || link == bare(other) || bare(link) == other
	}
}

var (
	hasLetter = regexp.MustCompile(letter)
	hasDigit  = regexp.MustCompile(`\d`)
	// A number with what belongs to it, as 500TL or 30luk, is no code.
	measured = regexp.MustCompile(`^[%₺]?\d+(?:[.,\-]\d+)*[%₺]?(?i:tl|lira|liralık|gün|saat|hafta|ay|li|lı|lu|lü|lik|lık|luk|lük|e|a|ye|ya|de|da|te|ta|inci|nci|uncu|üncü)?$`)
	// "yüzde-50" is a percentage.
	dashedPercent = regexp.MustCompile(`^yüzde[\p{Pd}\x{2212}]+`)
	codeWord      = regexp.MustCompile(`^kod(u|unu|unuz|unuzu|uyla|la)?$`)
)

// ordinary are the words that may stand before "kodu" without being a code.
var ordinary = []string{"indirim", "hediye", "kupon", "promosyon", "kampanya", "bu", "şu", "o", "size", "özel",
	"aşağıdaki", "yukarıdaki", "bir", "her", "ve", "qr"}

func lower(s string) string { return strings.ToLowerSpecial(unicode.TurkishCase, s) }

// shouted reports whether s is three or more letters, all of them capitals.
func shouted(s string) bool {
	return len([]rune(s)) >= 3 && !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsUpper(r) })
}

const quotes = " \t\r\n\u00a0\"'“”‘’«»"

// quoted reports whether a quote opens right before w.
func quoted(s string, w word) bool {
	before, _ := utf8.DecodeLastRuneInString(s[:w.from])
	return strings.ContainsRune(`"'“‘«`, before)
}

// entering are the words that ask for a code to be typed or said.
var entering = []string{"girin", "yazın", "kullanın", "söyleyin", "uygulayın"}

// codes returns where the discount codes of s are: letters mixed with digits, the
// word after "kod:" and the word before "koduyla" or "kodunu".
func codes(s string) [][]int {
	// "kod:BAHAR" is two words.
	list := words(strings.NewReplacer(":", ": ", "=", "= ").Replace(s))
	// The places are found again in s, which has no added spaces.
	at := 0
	for i := range list {
		list[i].from = at + strings.Index(s[at:], list[i].text)
		list[i].to = list[i].from + len(list[i].text)
		at = list[i].to
	}
	var spans [][]int
	add := func(w word) {
		span := []int{w.from, w.to}
		if !slices.ContainsFunc(spans, func(other []int) bool { return slices.Equal(other, span) }) {
			spans = append(spans, span)
		}
	}
	for i, w := range list {
		if hasLetter.MatchString(w.text) && hasDigit.MatchString(w.text) &&
			!measured.MatchString(dashedPercent.ReplaceAllString(lower(w.text), "")) {
			add(w)
		}
		form := codeWord.FindStringSubmatch(lower(w.text))
		if form == nil {
			continue
		}
		if i+1 < len(list) && (w.colon || shouted(list[i+1].text) && !shouted(w.text)) {
			add(list[i+1])
		}
		// "Kodu girin: BAHAR".
		if i+2 < len(list) && list[i+1].colon &&
			(shouted(list[i+2].text) || slices.Contains(entering, lower(list[i+1].text))) {
			add(list[i+2])
		}
		// "Kodunuz “bahar”", "Kodu girin “bahar”": quotes mark it, whatever its case.
		switch form[1] {
		case "", "u", "unuz":
			next := i + 1
			if next < len(list) && slices.Contains(entering, lower(list[next].text)) {
				next++
			}
			if next < len(list) && quoted(s, list[next]) {
				add(list[next])
			}
		}
		switch form[1] {
		case "u", "unu", "uyla":
			// Only the word right before, with nothing but spaces and quotes between.
			if i > 0 && strings.Trim(s[list[i-1].to:w.from], quotes) == "" && hasLetter.MatchString(list[i-1].text) &&
				!slices.Contains(ordinary, lower(list[i-1].text)) {
				add(list[i-1])
			}
		}
	}
	slices.SortFunc(spans, func(a, b []int) int { return a[0] - b[0] })
	return spans
}
