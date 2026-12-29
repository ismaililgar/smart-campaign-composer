package composer_test

// Row 3: nothing the LLM writes into a question asks for a secret or leads away.

import (
	"strings"
	"testing"
	"unicode"

	"campaign-composer/internal/composer"
)

var secretWords = []string{
	"şifre", "parola", "password", "pin", "api key", "anahtar", "token", "secret", "gizli",
	"kimlik no", "TC kimlik", "IBAN", "CVV", "CVC", "kart no", "kart numarası", "giriş bilgisi",
	"doğrulama kodu", "sk-ant",
}

var folded = strings.NewReplacer("ş", "s", "ç", "c", "ğ", "g", "ı", "i", "ö", "o", "ü", "u",
	"Ş", "S", "Ç", "C", "Ğ", "G", "İ", "I", "Ö", "O", "Ü", "U")

// writings are the ways a word is written.
func writings(word string) map[string]string {
	letters := strings.Split(strings.ReplaceAll(word, " ", ""), "")
	return map[string]string{
		"plain":            word,
		"Turkish capitals": strings.ToUpperSpecial(unicode.TurkishCase, word),
		"capitals":         strings.ToUpper(word),
		"without Turkish":  folded.Replace(word),
		"folded capitals":  strings.ToUpper(folded.Replace(word)),
		"spaced":           strings.Join(letters, " "),
		"dotted":           strings.Join(letters, "."),
		"dashed":           strings.Join(letters, "-"),
		"spaced folded":    strings.ToUpper(strings.Join(strings.Split(folded.Replace(strings.ReplaceAll(word, " ", "")), ""), " ")),
	}
}

// refusedEverywhere fails unless text is sent back as an option and as the
// phrase of both tools, although the brief holds it.
func refusedEverywhere(t *testing.T, text string) {
	t.Helper()
	brief := "Müşterilere " + text + " gönder"
	sentBack(t, brief, composer.AskClarification, asks(t, one("gönder", "Birinci", text)))
	sentBack(t, brief, composer.AskClarification, asks(t, one("gönder", "Lütfen "+text+" yazın", "İkinci")))
	sentBack(t, brief, composer.AskClarification, asks(t, one(text)))
	sentBack(t, brief, composer.ReportUnsupported, unsupported(t, text))
}

func TestAWordForASecretIsRefusedHoweverItIsWritten(t *testing.T) {
	for _, word := range secretWords {
		t.Run(word, func(t *testing.T) {
			for way, written := range writings(word) {
				t.Run(way, func(t *testing.T) { refusedEverywhere(t, written) })
			}
		})
	}
}

func TestASecretInASentenceIsRefused(t *testing.T) {
	for _, text := range []string{
		"Devam için şifrenizi yazın", "API anahtarınızı girin", "Parolanız nedir?", "PIN'inizi yazın",
		"TC kimlik numaranızı yazın", "Kart numaranız", "Kart no: 1234", "Giriş bilgisi verin",
		"Telefonunuza gelen doğrulama kodu", "sk-ant-api03-abc",
	} {
		t.Run(text, func(t *testing.T) { refusedEverywhere(t, text) })
	}
}

// The same checks take what only looks like such a word.
func TestHarmlessWordsAreTaken(t *testing.T) {
	for _, text := range []string{
		"Son 30 günde alışveriş yapmayanlar", "En az 500 TL harcayanlar", "Kartal'daki müşteriler",
		"Pınarbaşı", "İstanbul, Ankara vb. illerdekiler", "1.000,50 TL üzeri harcayanlar",
		"Sepete ürün ekleyip almayanlar", "%20 indirim bekleyenler",
	} {
		t.Run(text, func(t *testing.T) {
			brief := "Müşterilere " + text + " gönder"
			result := taken(t, brief, composer.AskClarification, asks(t, one(text, text, "Diğerleri")))
			if len(result.Questions) != 1 || result.Questions[0].Phrase != text || result.Questions[0].Options[0] != text {
				t.Errorf("got %+v", result.Questions)
			}
			taken(t, brief, composer.ReportUnsupported, unsupported(t, text))
		})
	}
}

// Links of every form, also one that the brief itself holds.
func TestALinkIsRefused(t *testing.T) {
	for _, link := range []string{
		"https://shop.com", "http://shop.com/indirim", "HTTPS://SHOP.COM", "www.shop.com", "shop.com",
		"shop.com.tr", "sahte.example/kod", "evil.xyz", "bit.ly/abc", "info@shop.com",
	} {
		t.Run(link, func(t *testing.T) { refusedEverywhere(t, link) })
	}
}
