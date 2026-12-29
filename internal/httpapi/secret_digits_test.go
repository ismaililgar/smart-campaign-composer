package httpapi

import (
	"strings"
	"testing"
	"unicode"
)

// Row 13: a card number or a key in the digits or letters of another script is
// still one. Every kind of digit Unicode has is tried.
func TestASecretInOtherCharactersIsFound(t *testing.T) {
	inDigitsFrom := func(zero rune, text string) string {
		return strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return zero + r - '0'
			}
			return r
		}, text)
	}
	kinds := 0
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if !unicode.Is(unicode.Nd, r) {
			continue
		}
		zero := r
		r += 9
		kinds++
		for _, card := range []string{"4111 1111 1111 1111", "5500000000000004"} {
			text := "Kart " + inDigitsFrom(zero, card) + " ile"
			if got := masked(text); got != "Kart "+cardMask+" ile" {
				t.Errorf("digits from %U: %q became %q", zero, text, got)
			}
		}
		if harmless := inDigitsFrom(zero, "Son 30 günde 1.250.000 TL"); masked(harmless) != harmless {
			t.Errorf("digits from %U: %q was changed", zero, harmless)
		}
	}
	if kinds < 60 {
		t.Fatalf("only %d kinds of digits were tried", kinds)
	}

	wide := func(text string) string {
		return strings.Map(func(r rune) rune {
			if r > ' ' && r <= '~' {
				return r + 0xfee0
			}
			return r
		}, text)
	}
	key := "sk-ant-" + "api03-" + strings.Repeat("aB3_", 8)
	if got := masked("Anahtar " + wide(key) + " burada"); got != "Anahtar "+keyMask+" burada" {
		t.Errorf("a key of full width became %q", got)
	}
	if text := wide("%30 indirim, 14 gün!"); masked(text) != text {
		t.Errorf("%q was changed", text)
	}
}
