package content_test

import (
	"slices"
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/segment"
)

// 23, row 10: "500 TL altı" is "under 500 TL", whatever follows.
func TestAltiRightAfterAnAmountInLiraIsNeverANumber(t *testing.T) {
	for _, amount := range []string{"500 TL", "₺500", "500₺", "500 lira", "beş yüz lira", "5 bin TL", "500 TL'ye"} {
		for _, unit := range []string{"gün", "saat", "hafta", "ay", "kat", "puan", "taksit"} {
			brief := amount + " altı " + unit + " alanlara haber ver"
			warnedByWord(t, brief, "6 "+unit+" sizi bekliyor", "6 "+unit, "altı")
			warnedByWord(t, brief, "6 ürün sizi bekliyor", "6", "altı")
		}
	}
	// Before another number the two words are read as one.
	for _, c := range []struct{ brief, text, found, word string }{
		{"500 TL altı iki ürün alanlara haber ver", "8 ürün sizi bekliyor", "8", "altı iki"},
		{"500 TL altı yüz kremini duyur", "600 kremini deneyin", "600", "altı yüz"},
		{"500 TL altı bin ürünü duyur", "6000 ürün sizi bekliyor", "6000", "altı bin"},
		{"₺500 ALTI İKİ ürün alanlara haber ver", "8 ürün sizi bekliyor", "8", "ALTI İKİ"},
	} {
		warnedByWord(t, c.brief, c.text, c.found, c.word)
	}
}

// 23, row 11.
func TestAltiThatDoesNotStandRightAfterAnAmountMayBeANumber(t *testing.T) {
	for _, c := range []struct{ brief, text string }{
		{"500 TL, altı ay geçerli kampanyayı duyur", "6 ay geçerli"},
		{"500 TL - altı saat alanlara haber ver", "6 saat sürecek"},
		{"500 TL ve altı saat alanlara haber ver", "6 saat sürecek"},
		{"altı saat süren kampanyayı duyur", "6 saat sürecek"},
		// Only an amount in lira.
		{"%50 altı gün boyunca geçerli", "6 gün sürecek"},
		{"50 puan altı gün boyunca geçerli", "6 gün sürecek"},
		// Only "altı", and only as the first word.
		{"500 TL yedi gün boyunca geçerli", "7 gün sürecek"},
		{"500 TL yüz altı gün boyunca geçerli", "106 gün sürecek"},
		// What the text says in words is not looked at.
		{"500 TL altı saat alanlara haber ver", "altı saat sürecek"},
		{"500 TL altı saat alanlara haber ver", "500 TL altı saat modelleri"},
		// The brief has the number in digits too.
		{"500 TL altı saat alanlara, 6 mağazada duyur", "6 ürün sizi bekliyor"},
	} {
		notWarned(t, c.brief, c.text)
	}
	// An amount or a percentage of the text is never warned about here.
	for _, c := range []struct{ brief, text string }{
		{"500 TL altı liralık çek gönder", "6 TL çek sizin"},
		{"500 TL altı % indirim gönder", "%6 indirim"},
	} {
		if got := content.Check(with("sms", c.text), both, c.brief); len(got) != 0 {
			t.Errorf("%q: refused: %+v", c.text, got)
		}
		got := content.Warnings(with("sms", c.text), both, c.brief, segment.Everyone())
		if slices.ContainsFunc(got, func(p content.Problem) bool { return p.Code == "word" }) {
			t.Errorf("%q, brief %q: %+v, want no word warning", c.text, c.brief, got)
		}
	}
}
