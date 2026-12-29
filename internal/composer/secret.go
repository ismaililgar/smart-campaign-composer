package composer

// This file knows the words for a secret. A question or an option that holds one
// could ask the marketer for it.

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The words are looked for in folded text, where every word stands between single
// spaces. An ending may follow, except for "pin": Pınarbaşı is a place.
// "anahtarlık", a key ring, is no secret.
var secretWords = regexp.MustCompile(`(?:^| )(?:sifre|parola|password|token|secret|gizli|iban|cvv|cvc|` +
	`anahtar(?:$| |[^l ]|l[^i ])|pin(?:$| )|api ?key|sk ant(?:$| )|tc kimli|giris bilgi|kart[a-z]* bilgi|` +
	`(?:dogrulama|onay|guvenlik|gelen) kod|(?:kimli[kg]|kart)[a-z]* (?:no(?:$| )|numara))`)

// spacedSecrets are looked for anywhere within letters that were written apart.
var spacedSecrets = regexp.MustCompile(`sifre|parola|password|token|secret|gizli|iban|cvv|cvc|anahtar|apikey|pin|skant|` +
	`tckimlik|girisbilgi|kartbilgi|(?:dogrulama|onay|guvenlik|gelen)kod|(?:kimlik|kart)(?:no|numara)`)

var plain = strings.NewReplacer("ç", "c", "ğ", "g", "ı", "i", "ö", "o", "ş", "s", "ü", "u", "â", "a", "î", "i", "û", "u")

// fold lowers s in Turkish, takes the Turkish marks off its letters and leaves
// only words between single spaces.
func fold(s string) []string {
	s = strings.Map(func(r rune) rune {
		if r >= '！' && r <= '～' { // full-width forms
			return r - '！' + '!'
		}
		return r
	}, s)
	s = plain.Replace(lower(s))
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.In(r, unicode.M, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point):
			return -1 // a letter written in two parts, and what is not seen
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			return r
		}
		return ' '
	}, s)
	return strings.Fields(s)
}

// asksSecret reports whether s holds a word for a secret, also one spelled out as
// "ş i f r e".
func asksSecret(s string) bool {
	var words []string
	letters := "" // the single letters in a row so far
	count := 0
	spelled := false
	end := func() {
		if count > 0 {
			words = append(words, letters)
			spelled = spelled || count > 1 && spacedSecrets.MatchString(letters)
		}
		letters, count = "", 0
	}
	all := fold(s)
	for _, w := range all {
		if utf8.RuneCountInString(w) == 1 {
			letters += w
			count++
			continue
		}
		end()
		words = append(words, w)
	}
	end()
	return spelled || secretWords.MatchString(strings.Join(all, " ")) ||
		secretWords.MatchString(strings.Join(words, " "))
}
