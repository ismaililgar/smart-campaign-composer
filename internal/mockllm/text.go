package mockllm

// This file cuts a text into folded words that remember where they stand, so
// that a quote is always whole words of what was written.

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var plain = strings.NewReplacer("ç", "c", "ğ", "g", "ı", "i", "ö", "o", "ş", "s", "ü", "u", "â", "a", "î", "i", "û", "u",
	"’", "'", "‘", "'")

// fold lowers s and takes the Turkish marks off, rune for rune.
func fold(s string) string {
	return plain.Replace(strings.ToLowerSpecial(unicode.TurkishCase, strings.ReplaceAll(s, "I", "i")))
}

// token is a word, a punctuation mark or a link. from and to are its runes in
// the text.
type token struct {
	f        string
	from, to int
}

const marks = `.,;:!?()"“”«»…`

func tokens(text []rune) []token {
	var all []token
	add := func(from, to int) {
		if from < to {
			all = append(all, token{fold(string(text[from:to])), from, to})
		}
	}
	for from := 0; from < len(text); {
		if unicode.IsSpace(text[from]) {
			from++
			continue
		}
		to := from
		for to < len(text) && !unicode.IsSpace(text[to]) {
			to++
		}
		word := strings.TrimRight(string(text[from:to]), ".,;:!?")
		if linkPattern.MatchString(word) {
			end := from + len([]rune(word))
			add(from, end)
			for i := end; i < to; i++ {
				add(i, i+1)
			}
			from = to
			continue
		}
		start := from
		for i := from; i < to; i++ {
			between := i > 0 && i+1 < len(text) && unicode.IsDigit(text[i-1]) && unicode.IsDigit(text[i+1])
			quote := strings.ContainsRune(`'’‘`, text[i]) && (i == from || i == to-1)
			if quote || strings.ContainsRune(marks, text[i]) && !((text[i] == '.' || text[i] == ',') && between) {
				add(start, i)
				add(i, i+1)
				start = i + 1
			}
		}
		add(start, to)
		from = to
	}
	return all
}

// scan is a text whose explained words are blanked out as they are taken.
type scan struct {
	text  []rune
	words []token
	left  []string // the folded word, "#" once taken, "@" once taken as a city
}

func newScan(text string) *scan {
	s := &scan{text: []rune(text)}
	s.words = numbers(tokens(s.text))
	for _, w := range s.words {
		s.left = append(s.left, w.f)
	}
	return s
}

// quote is words first to last as they were written.
func (s *scan) quote(first, last int) string {
	return strings.Join(strings.Fields(string(s.text[s.words[first].from:s.words[last].to])), " ")
}

// found is one match: its words and its named groups.
type found struct {
	first, last int
	groups      map[string]string
	at          map[string]int // the word at which a group starts
}

// Every pattern takes whole words.
func pattern(body string) *regexp.Regexp { return regexp.MustCompile(` (?:` + body + `) `) }

// take blanks every match of re with mark and returns the matches.
func (s *scan) take(re *regexp.Regexp, mark string) []found {
	var all []found
	for {
		line := " " + strings.Join(s.left, " ") + " "
		at := re.FindStringSubmatchIndex(line)
		if at == nil {
			return all
		}
		word := func(offset int) int { return strings.Count(line[:offset], " ") - 1 }
		m := found{first: word(at[0] + 1), last: word(at[1] - 1), groups: map[string]string{}, at: map[string]int{}}
		for i, name := range re.SubexpNames() {
			if name != "" && at[2*i] >= 0 {
				m.groups[name], m.at[name] = line[at[2*i]:at[2*i+1]], word(at[2*i])
			}
		}
		for i := m.first; i <= m.last; i++ {
			if s.left[i] != "@" {
				s.left[i] = mark
			}
		}
		all = append(all, m)
	}
}

// is reports whether word i is one of list.
func (s *scan) is(i int, list []string) bool {
	return i >= 0 && i < len(s.words) && slices.Contains(list, s.words[i].f)
}
