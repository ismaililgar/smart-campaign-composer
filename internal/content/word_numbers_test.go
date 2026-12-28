package content_test

import (
	"slices"
	"strings"
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/segment"
)

// wordWarning is the warning of a number that only word gives.
func wordWarning(field, found, word string) content.Problem {
	return content.Problem{Field: field, Code: "word", Found: found, Word: word}
}

// warnedByWord fails unless text is accepted and, in every field, gets the word
// warning for found and nothing else.
func warnedByWord(t *testing.T, brief, text, found, word string) {
	t.Helper()
	accepted(t, text, brief)
	for _, field := range fields {
		got := content.Warnings(with(field, text), both, brief, segment.Everyone())
		if want := []content.Problem{wordWarning(field, found, word)}; !slices.Equal(got, want) {
			t.Errorf("%s %q, brief %q: %+v, want %+v", field, text, brief, got, want)
		}
	}
}

// notWarned fails unless text is accepted and gets no warning in any field.
func notWarned(t *testing.T, brief, text string) {
	t.Helper()
	accepted(t, text, brief)
	for _, field := range fields {
		if got := content.Warnings(with(field, text), both, brief, segment.Everyone()); len(got) != 0 {
			t.Errorf("%s %q, brief %q: %+v, want no warning", field, text, brief, got)
		}
	}
}

// 23, row 1.
func TestANumberThatOnlyAWordGivesIsWarnedAbout(t *testing.T) {
	for _, c := range []struct{ brief, text, found, word string }{
		{"500 TL altı alışveriş yapanlara indirim gönder", "6 ürün sizi bekliyor", "6", "altı"},
		{"yüz bakım ürünlerinde indirim gönder", "100 ürün sizi bekliyor", "100", "yüz"},
		{"kırk yılda bir gelen fırsatı duyur", "40 üründe fırsat", "40", "kırk"},
		{"servise bin hatırlatması gönder", "1000 ürün sizi bekliyor", "1000", "bin"},
		{"Müşteri yedi, beğendi: menüyü duyur", "7 menü sizi bekliyor", "7", "yedi"},
		// Three letters in common are another word.
		{"iki halı alanlara haber ver", "2 halka sizi bekliyor", "2", "iki"},
		// Without a next word there is nothing to be the same.
		{"Sayımız yedi, herkese duyur", "Sizi bekleyen sayı: 7", "7", "yedi"},
		{"Kapıdaki sayı yedi", "7 ürün sizi bekliyor", "7", "yedi"},
		{"yedi menü için duyuru gönder", "Menü sayısı: 7.", "7", "yedi"},
	} {
		warnedByWord(t, c.brief, c.text, c.found, c.word)
	}
}

// 23, row 2.
func TestAWordNumberIsWarnedAboutInEveryFieldThatIsOn(t *testing.T) {
	const brief = "kırk yılda bir gelen fırsatı duyur"
	texts := content.Texts{SMS: "40 üründe fırsat", Subject: "40 üründe fırsat", Body: "40 üründe fırsat"}
	for name, c := range map[string]struct {
		on     content.Channels
		fields []string
	}{
		"both":  {both, fields},
		"sms":   {smsOnly, []string{"sms"}},
		"email": {emailOnly, []string{"subject", "body"}},
	} {
		var want []content.Problem
		for _, field := range c.fields {
			want = append(want, wordWarning(field, "40", "kırk"))
		}
		if got := content.Warnings(texts, c.on, brief, segment.Everyone()); !slices.Equal(got, want) {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
}

// 23, row 3: the word is named as the brief writes it, the number as the text does.
func TestAWordNumberIsWarnedAboutInCapitalsWithAnEndingAndWithAPoint(t *testing.T) {
	for _, c := range []struct{ brief, text, found, word string }{
		{"500 TL ALTI SEPETLERE HATIRLATMA", "6 ÜRÜN SİZİ BEKLİYOR", "6", "ALTI"},
		{"YÜZ BAKIM ürünlerinde fırsat", "100 ürün sizi bekliyor", "100", "YÜZ"},
		{"YÜZ BAKIM ürünlerinde fırsat", "100'lük set sizi bekliyor", "100", "YÜZ"},
		{"bin kere teşekkür et", "1.000 ürün sizi bekliyor", "1.000", "bin"},
	} {
		warnedByWord(t, c.brief, c.text, c.found, c.word)
	}
}

// 23, row 4: "altı" and "yüz" alone may be other words whatever follows.
func TestAltiAndYuzAloneAreWarnedAboutBeforeTheSameWord(t *testing.T) {
	for _, c := range []struct{ brief, text, found, word string }{
		{"500 TL altı ürünleri duyur", "6 ürün sizi bekliyor", "6", "altı"},
		{"yüz kremi alanlara haber ver", "100 krem sizi bekliyor", "100", "yüz"},
	} {
		warnedByWord(t, c.brief, c.text, c.found, c.word)
	}
}

// 23, row 5. "bir" alone is no number of a brief, so a text may not say 1 for it.
func TestAWordNumberBeforeTheSameWordIsNotWarnedAbout(t *testing.T) {
	for word, digits := range map[string]string{
		"iki": "2", "üç": "3", "dört": "4", "beş": "5", "yedi": "7", "sekiz": "8", "dokuz": "9", "on": "10",
		"yirmi": "20", "otuz": "30", "kırk": "40", "elli": "50", "altmış": "60", "yetmiş": "70",
		"seksen": "80", "doksan": "90", "bin": "1000", "milyon": "1000000", "milyar": "1000000000",
	} {
		brief := word + " halı alanlara haber ver"
		notWarned(t, brief, digits+" halı sizi bekliyor")
		// One word is the beginning of the other.
		notWarned(t, brief, digits+" halıya özel fırsat")
	}
	for _, c := range []struct{ brief, text string }{
		// The first four letters agree.
		{"iki halıya bakanlara haber ver", "2 halılar sizi bekliyor"},
		{"iki halılar için duyur", "2 halı sizi bekliyor"},
		// A short word that begins the other.
		{"üç al iki öde kampanyasını duyur", "3 al 2 öde"},
		{"üç al iki öde kampanyasını duyur", "3 alana 2 öde"},
		{"İKİ HALI alanlara haber ver", "2 halı sizi bekliyor"},
	} {
		notWarned(t, c.brief, c.text)
	}
	const brief = "bir halı alanlara haber ver"
	got := content.Warnings(with("sms", "1 halı sizi bekliyor"), both, brief, segment.Everyone())
	if len(got) != 0 {
		t.Errorf("1 for bir: %+v", got)
	}
	refused(t, "1 halı sizi bekliyor", brief, "number", "1")
}

// 23, row 6.
func TestANumberThatTheBriefAlsoWritesInDigitsOrWithAUnitIsNotWarnedAbout(t *testing.T) {
	for _, c := range []struct{ brief, text string }{
		{"500 TL altı ürünleri, son 6 ayda alışveriş yapanlara duyur", "6 ürün sizi bekliyor"},
		{"500 TL altı ürünleri 6 mağazada duyur", "6 ürün sizi bekliyor"},
		{"6 mağazada 500 TL altı ürünleri duyur", "6 ürün sizi bekliyor"},
		{"altı gün süren kampanyayı duyur", "6 ürün sizi bekliyor"},
		{"altı gün süren kampanyayı duyur", "6 gün sürecek"},
		{"yedi günlük kampanyayı duyur", "7 ürün sizi bekliyor"},
	} {
		notWarned(t, c.brief, c.text)
	}
	// A percentage and an amount are no bare number.
	for _, brief := range []string{
		"500 TL altı ürünlere %6 indirim gönder",
		"500 TL altı ürünlere 6 TL indirim gönder",
	} {
		warnedByWord(t, brief, "6 ürün sizi bekliyor", "6", "altı")
	}
}

// 23, row 7: what a text may hold is as before, and so is what else it gets.
func TestATextWithAKindOrInWordsIsAsBefore(t *testing.T) {
	const brief = "altı halı alanlara haber ver"
	for _, text := range []string{"Sizin için %6", "Sizin için 6 TL", "6 gün sürecek"} {
		refused(t, text, brief, "number", "6")
		for _, p := range content.Warnings(with("sms", text), both, brief, segment.Everyone()) {
			if p.Code == "word" {
				t.Errorf("%q: %+v", text, p)
			}
		}
	}
	notWarned(t, brief, "altı halı sizi bekliyor")
	notWarned(t, "500 TL altı ürünleri duyur", "altı ürün sizi bekliyor")
}

// 23, row 1: one warning, also when the number stands twice.
func TestAWordNumberThatStandsTwiceIsWarnedAboutOnce(t *testing.T) {
	const brief = "kırk yılda bir gelen fırsatı duyur"
	text := strings.Repeat("40 üründe fırsat. ", 2)
	got := content.Warnings(with("sms", text), both, brief, segment.Everyone())
	if want := []content.Problem{wordWarning("sms", "40", "kırk")}; !slices.Equal(got, want) {
		t.Errorf("%+v, want %+v", got, want)
	}
}
