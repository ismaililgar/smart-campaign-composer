package composer_test

// What may be quoted and offered: whole words of the marketer, no word for a
// secret, no other alphabet and no link written around the check.

import (
	"strings"
	"testing"

	"campaign-composer/internal/composer"
)

// quoted fails unless phrase is taken from the brief or an answer, for a
// question, for the reason and as the tone.
func quoted(t *testing.T, brief, phrase string, answers ...composer.Answer) {
	t.Helper()
	result := taken(t, brief, composer.AskClarification, asks(t, one(phrase)), answers...)
	if len(result.Questions) != 1 || result.Questions[0].Phrase != phrase {
		t.Errorf("brief %q: got %+v, want the phrase %q", brief, result.Questions, phrase)
	}
	result = taken(t, brief, composer.ReportUnsupported, unsupported(t, phrase), answers...)
	if result.Text != "“"+phrase+"” desteklenmiyor." {
		t.Errorf("brief %q: got %q, want the phrase %q", brief, result.Text, phrase)
	}
	result = taken(t, brief, composer.ProposeSegment, proposal(`"tone":`+encode(t, phrase)), answers...)
	if result.Tone != phrase {
		t.Errorf("brief %q: got tone %q, want %q", brief, result.Tone, phrase)
	}
}

func notQuoted(t *testing.T, brief, phrase string, answers ...composer.Answer) {
	t.Helper()
	sentBack(t, brief, composer.AskClarification, asks(t, one(phrase)), answers...)
	sentBack(t, brief, composer.ReportUnsupported, unsupported(t, phrase), answers...)
	sentBack(t, brief, composer.ProposeSegment, proposal(`"tone":`+encode(t, phrase)), answers...)
}

func TestAPhraseOfWholeWordsIsTaken(t *testing.T) {
	for name, c := range map[string]struct{ brief, phrase string }{
		"before an apostrophe":        {"Ankara'dan alışveriş yapanlar", "Ankara"},
		"before a curly apostrophe":   {"Ankara’dan alışveriş yapanlar", "Ankara"},
		"after an apostrophe":         {"Ankara'dan alışveriş yapanlar", "dan"},
		"the first word":              {"kadın müşteriler gelsin", "kadın"},
		"the last word":               {"gelsin bütün kadın", "kadın"},
		"the whole text":              {"kadın", "kadın"},
		"before a comma":              {"herkes, kadın, gelsin", "kadın"},
		"in brackets":                 {"herkes (kadın) gelsin", "kadın"},
		"beside a line break":         {"herkes\nkadın\ngelsin", "kadın"},
		"the whole longer word":       {"yalnız kadınlara gönder", "kadınlara"},
		"inside a word, then whole":   {"kadınlara değil her kadın gelsin", "kadın"},
		"whole, then inside a word":   {"her kadın gelsin, kadınlara gönder", "kadın"},
		"a number whole the 2nd time": {"Son 30 günde ya da 0 günde alanlar", "0 günde"},
		"several whole words":         {"Son 30 günde alışveriş yapmayan kişiler", "alışveriş yapmayan"},
	} {
		t.Run(name, func(t *testing.T) { quoted(t, c.brief, c.phrase) })
	}
}

func TestAPhraseOfATypedAnswerIsOfWholeWords(t *testing.T) {
	const brief = "herkese gönder"
	answer := composer.Answer{Question: "Kime?", Text: "kadınlara ve Ankara'dan alanlar", Typed: true}
	for _, phrase := range []string{"kadınlara", "Ankara", "alanlar", "kadınlara ve Ankara"} {
		quoted(t, brief, phrase, answer)
	}
	for _, phrase := range []string{"kadın", "Anka", "alan"} {
		notQuoted(t, brief, phrase, answer)
	}
}

func TestAPhraseThatCutsAWordGoesBack(t *testing.T) {
	for name, c := range map[string]struct{ brief, phrase string }{
		"the opposite":            {"alışveriş yapmayan kişiler", "alışveriş yap"},
		"an ending left off":      {"yalnız kadınlara gönder", "kadın"},
		"a number cut in front":   {"Son 30 günde alanlar", "0 günde"},
		"a number cut behind":     {"Son günde 30 alanlar", "günde 3"},
		"a word cut in front":     {"alışveriş yapmayan kişiler", "veriş yapmayan"},
		"before a Turkish letter": {"alışveriş yapmayan kişiler", "al"},
		"after a Turkish letter":  {"alışveriş yapmayan kişiler", "veriş"},
		"before a digit":          {"kod A1 alanlar", "A"},
		"cut everywhere it is":    {"kadınlara ve kadınlar", "kadın"},
	} {
		t.Run(name, func(t *testing.T) { notQuoted(t, c.brief, c.phrase) })
	}
}

func TestMoreWordsForASecretAreRefused(t *testing.T) {
	for _, word := range []string{"onay kodu", "güvenlik kodu", "gelen kod", "kart bilgisi", "kart bilgileri"} {
		t.Run(word, func(t *testing.T) {
			for way, written := range writings(word) {
				t.Run(way, func(t *testing.T) { refusedEverywhere(t, written) })
			}
		})
	}
	for _, text := range []string{
		"Onay kodunuzu yazın", "Güvenlik kodunu girin", "SMS ile gelen kodu yazın", "Telefona gelen kodunuz",
		"Kart bilginizi girin", "Kart bilgilerinizi yazın", "kart bilgisini paylaşın",
	} {
		t.Run(text, func(t *testing.T) {
			refusedEverywhere(t, text)
			sentBack(t, "Müşterilere "+text+" gönder", composer.ProposeSegment, proposal(`"tone":`+encode(t, text)))
		})
	}
}

func TestOtherCodesAreNoSecret(t *testing.T) {
	for _, text := range []string{"İndirim kodu kullananlar", "Kampanya kodu", "Posta kodu 34"} {
		t.Run(text, func(t *testing.T) {
			brief := "Müşterilere " + text + " gönder"
			quoted(t, brief, text)
			taken(t, brief, composer.AskClarification, asks(t, one("gönder", text, "Diğerleri")))
		})
	}
}

// Letters that look Latin and are not: Cyrillic а and о, Greek omicron.
func TestALetterOfAnotherAlphabetIsRefused(t *testing.T) {
	for name, text := range map[string]string{
		"a secret with a Cyrillic a": "p\u0430rola",
		"a secret with a Greek o":    "t\u03bfken",
		"a plain word with one":      "\u0430lanlar",
		"a Cyrillic word":            "покупатели",
		"an Arabic word":             "عملاء",
	} {
		t.Run(name, func(t *testing.T) {
			refusedEverywhere(t, text)
			sentBack(t, "Müşterilere "+text+" gönder", composer.ProposeSegment, proposal(`"tone":`+encode(t, text)))
		})
	}
}

// Pinning once options are read: every Latin letter stays.
func TestLatinLettersWithMarksAreTaken(t *testing.T) {
	for _, text := range []string{"Çağlayan'daki âlî müşteriler", "José Müller ve Žofie", "ĞÜŞİÖÇ ığüşöç"} {
		brief := "Müşterilere " + text + " gönder"
		quoted(t, brief, text)
		taken(t, brief, composer.AskClarification, asks(t, one("gönder", text, "Diğerleri")))
	}
}

func TestALinkWrittenAroundIsRefusedInAnOption(t *testing.T) {
	for _, link := range []string{"sahte[.]com", "sahte(.)com", "sahte[.]com/kod", "sahte nokta com"} {
		t.Run(link, func(t *testing.T) {
			for _, option := range []string{link, "Bakın: " + link + " adresi"} {
				sentBack(t, "Müşterilere "+option+" gönder", composer.AskClarification,
					asks(t, one("gönder", "Birinci", strings.TrimSpace(option))))
			}
		})
	}
	const brief = "Satış noktasından alanlara gönder"
	taken(t, brief, composer.AskClarification,
		asks(t, one("gönder", "Satış noktasından alanlar", "Nokta atışı (yalnız yeniler)")))
}

// From the blind check: macOS writes ü as u and a mark.
func TestAPhraseKeepsTheMarksOfItsLetters(t *testing.T) {
	const brief = "bugu\u0308n alis\u0327veris\u0327 yapanlar"
	notQuoted(t, brief, "bugu")
	notQuoted(t, brief, "alis")
	quoted(t, brief, "bugu\u0308n")
}
