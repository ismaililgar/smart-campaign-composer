package content_test

import (
	"fmt"
	"strings"
	"testing"
	"unicode"

	"campaign-composer/internal/content"
)

var (
	both      = content.Channels{SMS: true, Email: true}
	smsOnly   = content.Channels{SMS: true}
	emailOnly = content.Channels{Email: true}
	fields    = []string{"sms", "subject", "body"}
)

const plain = "Merhaba, sizi bekliyoruz"

// with returns good texts for both channels, with text in field.
func with(field, text string) content.Texts {
	t := content.Texts{SMS: plain, Subject: plain, Body: plain}
	switch field {
	case "sms":
		t.SMS = text
	case "subject":
		t.Subject = text
	case "body":
		t.Body = text
	default:
		panic(field)
	}
	return t
}

// accepted fails unless text may be stored in every field.
func accepted(t *testing.T, text, brief string) {
	t.Helper()
	for _, field := range fields {
		if got := content.Check(with(field, text), both, brief); len(got) != 0 {
			t.Errorf("%s %q, brief %q: %+v, want it accepted", field, text, brief, got)
		}
	}
}

// refused fails unless text is refused in every field with code and nothing
// else. Found must be a piece of the text that holds found.
func refused(t *testing.T, text, brief, code, found string) {
	t.Helper()
	for _, field := range fields {
		got := content.Check(with(field, text), both, brief)
		if len(got) == 0 {
			t.Errorf("%s %q, brief %q: accepted, want %s", field, text, brief, code)
			continue
		}
		for _, p := range got {
			if p.Field != field || p.Code != code || p.Found == "" || !strings.Contains(text, p.Found) ||
				!strings.Contains(p.Found, found) {
				t.Errorf("%s %q, brief %q: %+v, want %s with %q", field, text, brief, p, code, found)
			}
		}
	}
}

// has reports a problem of field with one of codes.
func has(problems []content.Problem, field string, codes ...string) bool {
	for _, p := range problems {
		for _, code := range codes {
			if p.Field == field && p.Code == code {
				return true
			}
		}
	}
	return false
}

// Row 1.
func TestTheThreeVariablesAreAccepted(t *testing.T) {
	for _, v := range []string{"{{first_name}}", "{{last_name}}", "{{city}}"} {
		accepted(t, "Merhaba "+v+", hoş geldiniz", "Herkese indirim gönder")
	}
	accepted(t, "{{first_name}} {{last_name}}, {{city}} mağazamız açık", "Herkese indirim gönder")
}

// Row 1.
func TestAnyOtherVariableOrStrayBraceIsRefused(t *testing.T) {
	for _, piece := range []string{"{{name}}", "{{phone}}", "{{email}}", "{{First_Name}}", "{{ first_name }}",
		"{first_name}", "{{}}", "{{", "}}", "{{first_name}", "{first_name}}"} {
		refused(t, "Merhaba "+piece+" hoş geldiniz", "Herkese indirim gönder", "variable", "")
	}
}

// Row 2.
func TestALinkThatIsNotInTheBriefIsRefused(t *testing.T) {
	for _, link := range []string{"https://shop.com", "http://shop.com", "shop.com", "www.shop.com",
		"magaza.shop.com", "shop.com/indirim", "shop.com.tr", "evil.xyz", "info@shop.com"} {
		refused(t, "Bakın: "+link+" sizi bekliyor", "Herkese indirim gönder", "link", "")
	}
	got := content.Check(with("sms", "Bakın: evil.xyz sizi bekliyor"), both, "Herkese indirim gönder")
	if len(got) != 1 || got[0] != (content.Problem{Field: "sms", Code: "link", Found: "evil.xyz"}) {
		t.Errorf("got %+v, want the link as written", got)
	}
}

// Row 2: the link of the brief, and what only looks like it.
func TestOnlyTheLinkOfTheBriefIsAccepted(t *testing.T) {
	const withScheme = "Herkese https://shop.com/indirim adresini gönder."
	const bare = "Herkese shop.com/indirim adresini gönder."
	for _, brief := range []string{withScheme, bare} {
		for _, link := range []string{"https://shop.com/indirim", "shop.com/indirim"} {
			accepted(t, "Bakın: "+link+" sizi bekliyor", brief)
			accepted(t, "Adresimiz "+link+".", brief) // the full stop ends the sentence
		}
		for _, other := range []string{
			"https://www.shop.com/indirim", "https://magaza.shop.com/indirim", "shop.com/baska",
			"https://shop.com", "shop.com/indirim/baska", "shop.com.evil.net/indirim",
			"https://shop.com.evil.net", "https://shop.com@evil.com", "https://shop.com@evil.com/indirim",
			"https://sh\u043ep.com/indirim" /* a Cyrillic о */, "sh\u043ep.com/indirim", "indirim@shop.com",
		} {
			refused(t, "Bakın: "+other+" sizi bekliyor", brief, "link", "")
		}
	}
	// A second link beside the one of the brief.
	refused(t, "shop.com/indirim ya da evil.xyz", bare, "link", "evil.xyz")
}

// Row 3.
func TestAVariableNextToALinkIsRefused(t *testing.T) {
	for _, link := range []string{"{{first_name}}.com", "{{last_name}}.com", "{{city}}.com", "evil{{city}}.com",
		"{{first_name}}.com.tr", "https://{{first_name}}.com", "shop.com/{{first_name}}"} {
		refused(t, "Bakın: "+link+" sizi bekliyor", "Herkese shop.com adresini gönder", "link", "")
	}
}

// Row 4.
func TestANumberOfTheBriefIsAccepted(t *testing.T) {
	for _, c := range []struct{ brief, text string }{
		{"Herkese %30 indirim gönder", "%30 indirim sizi bekliyor"},
		{"Herkese %30 indirim gönder", "30% indirim sizi bekliyor"},
		{"Herkese %30 indirim gönder", "Yüzde 30 indirim sizi bekliyor"},
		{"Herkese yüzde 30 indirim gönder", "%30 indirim sizi bekliyor"},
		{"Herkese 5.000 TL çek gönder", "5.000 TL sizi bekliyor"},
		{"Herkese 5.000 TL çek gönder", "5000 TL sizi bekliyor"},
		{"Herkese 5.000 TL çek gönder", "₺5.000 sizi bekliyor"},
		{"Herkese ₺5.000 çek gönder", "5000 TL sizi bekliyor"},
		{"Herkese 250,50 TL çek gönder", "250,50 TL sizi bekliyor"},
		{"Kampanya 3 gün sürecek, herkese gönder", "Son 3 gün"},
		{"Son 30 günde alışveriş yapanlara %15 indirim gönder", "%15 indirim sizi bekliyor"},
	} {
		accepted(t, c.text, c.brief)
	}
}

// Row 4.
func TestANumberThatIsNotInTheBriefIsRefused(t *testing.T) {
	for _, c := range []struct{ brief, text, found string }{
		{"Herkese %30 indirim gönder", "%40 indirim sizi bekliyor", "40"},
		{"Herkese %30 indirim gönder", "40% indirim sizi bekliyor", "40"},
		{"Herkese %30 indirim gönder", "Yüzde 40 indirim sizi bekliyor", "40"},
		{"Herkese indirim gönder", "%30 indirim sizi bekliyor", "30"},
		{"Son 30 günde alışveriş yapanlara indirim gönder", "%30 indirim sizi bekliyor", "30"},
		{"Herkese %30 indirim gönder", "30 gün sürecek indirim", "30"},
		{"Herkese %30 indirim gönder", "30 TL indirim sizi bekliyor", "30"},
		{"Herkese 30 TL indirim gönder", "%30 indirim sizi bekliyor", "30"},
		{"Herkese 5.000 TL çek gönder", "500 TL sizi bekliyor", "500"},
		{"Herkese 5.000 TL çek gönder", "₺50.000 sizi bekliyor", "50.000"},
		{"Herkese 250,50 TL çek gönder", "250 TL sizi bekliyor", "250"},
		{"Kampanya 3 gün sürecek, herkese gönder", "Son 7 gün", "7"},
		{"Herkese indirim gönder", "Bizi 100 kişi seçti", "100"},
		{"Herkese %30 indirim gönder", "%30 indirim ve 100 TL çek", "100"},
	} {
		refused(t, c.text, c.brief, "number", c.found)
	}
	got := content.Check(with("sms", "%90 indirim sizi bekliyor"), both, "Herkese %30 indirim gönder")
	if len(got) != 1 || got[0] != (content.Problem{Field: "sms", Code: "number", Found: "%90"}) {
		t.Errorf("got %+v, want the number as written", got)
	}
}

var (
	units = []string{"", "bir", "iki", "üç", "dört", "beş", "altı", "yedi", "sekiz", "dokuz"}
	tens  = []string{"", "on", "yirmi", "otuz", "kırk", "elli", "altmış", "yetmiş", "seksen", "doksan"}
)

// spell writes n, 1 to 999,999, in Turkish words.
func spell(n int) string {
	var words []string
	below := func(n int) {
		if h := n / 100; h > 0 {
			if h > 1 {
				words = append(words, units[h])
			}
			words = append(words, "yüz")
		}
		if t := n / 10 % 10; t > 0 {
			words = append(words, tens[t])
		}
		if u := n % 10; u > 0 {
			words = append(words, units[u])
		}
	}
	if th := n / 1000; th > 0 {
		if th > 1 {
			below(th)
		}
		words = append(words, "bin")
	}
	below(n % 1000)
	return strings.Join(words, " ")
}

// Row 5: every number to 999, then a spread and the edges of the thousands.
func TestPercentagesAndAmountsInWordsCountLikeDigits(t *testing.T) {
	var numbers []int
	for n := 1; n <= 999; n++ {
		numbers = append(numbers, n)
	}
	for n := 1000; n <= 999_999; n += 7919 {
		numbers = append(numbers, n)
	}
	numbers = append(numbers, 1000, 1001, 1100, 1999, 2000, 10_000, 11_011, 100_000, 101_101, 999_000, 999_999)

	check := func(brief, text string, ok bool) {
		t.Helper()
		got := content.Check(with("sms", text), both, brief)
		if ok && len(got) != 0 || !ok && !has(got, "sms", "number") {
			t.Fatalf("text %q, brief %q: %+v, want accepted %v", text, brief, got, ok)
		}
	}
	for _, n := range numbers {
		other := n + 1
		if other > 999_999 {
			other = n - 1
		}
		for _, form := range []struct{ digits, words string }{
			{"%%%d indirim", "yüzde %s indirim"}, {"%d TL indirim", "%s TL indirim"},
		} {
			written := fmt.Sprintf(form.words, spell(n))
			check("Herkese "+fmt.Sprintf(form.digits, n)+" gönder", written, true)
			check("Herkese "+written+" gönder", fmt.Sprintf(form.digits, n), true)
			check("Herkese "+fmt.Sprintf(form.digits, other)+" gönder", written, false)
			check("Herkese "+written+" gönder", fmt.Sprintf(form.digits, other), false)
		}
	}
	accepted(t, "Yüzde Otuz indirim", "Herkese %30 indirim gönder")
	accepted(t, "YÜZDE ELLİ İNDİRİM", "Herkese %50 indirim gönder")
	accepted(t, "beş bin lira hediye çeki", "Herkese 5.000 TL çek gönder")
	refused(t, "yüzde otuz indirim", "Herkese %20 indirim gönder", "number", "otuz")
}

// Row 5.
func TestNumbersInWordsWithEveryUnit(t *testing.T) {
	for _, unit := range []string{"gün", "saat", "hafta", "ay", "kat", "puan", "taksit"} {
		for _, n := range []int{2, 3, 10, 24, 100, 1000} {
			words, digits := spell(n)+" "+unit, fmt.Sprintf("%d %s", n, unit)
			accepted(t, words+" sizin", "Herkese "+digits+" ile gönder")
			accepted(t, digits+" sizin", "Herkese "+words+" ile gönder")
			refused(t, words+" sizin", fmt.Sprintf("Herkese %d %s ile gönder", n+1, unit), "number", "")
			refused(t, words+" sizin", "Herkese indirim gönder", "number", "")
		}
	}
}

// Row 5.
func TestSomeNumberWordsAreNoNumbers(t *testing.T) {
	for _, text := range []string{"Güzel bir gün dileriz", "Her şey bir tıkla elinizde",
		"On numara fırsat sizi bekliyor", "Sepetinize iki ürün ekleyin"} {
		accepted(t, text, "Herkese indirim gönder")
	}
}

// Row 6.
func TestACodeThatIsNotInTheBriefIsRefused(t *testing.T) {
	for _, code := range []string{"BAHAR", "bahar", "Bahar", "BAHAR25", "bahar25", "25BAHAR", "B4H4R"} {
		for _, text := range []string{"Kod: " + code, code + " koduyla alın"} {
			for _, field := range fields {
				found := false
				for _, p := range content.Check(with(field, text), both, "Herkese indirim gönder") {
					found = found || p.Field == field && p.Code == "code" && strings.Contains(p.Found, code)
				}
				if !found {
					t.Errorf("%s %q: want code with %q", field, text, code)
				}
			}
		}
	}
	for _, text := range []string{"BAHAR25 ile alışveriş yapın", "bahar25 sizin", "kod: BAHAR", "KOD: BAHAR"} {
		got := content.Check(with("sms", text), both, "Herkese indirim gönder")
		if !has(got, "sms", "code") {
			t.Errorf("%q: %+v, want code", text, got)
		}
	}
	got := content.Check(with("sms", "Kod: KIS30"), both, "Herkese BAHAR25 kodunu gönder")
	if !has(got, "sms", "code") {
		t.Errorf("another code than that of the brief: %+v, want code", got)
	}
}

// Row 6.
func TestACodeOfTheBriefAndWordsAboutCodesAreAccepted(t *testing.T) {
	for _, code := range []string{"BAHAR", "bahar", "BAHAR25", "B4H4R"} {
		brief := "Herkese " + code + " kodunu gönder"
		accepted(t, "Kod: "+code, brief)
		accepted(t, code+" koduyla alın", brief)
	}
	accepted(t, "indirim kodunu kullanın", "Herkese indirim gönder")
	accepted(t, "bu kodu kasada söyleyin", "Herkese indirim gönder")
	accepted(t, "500TL indirim sizin", "Herkese 500 TL indirim gönder")
}

// forbidden is every control and format character, and U+FFFD.
func forbidden() []rune {
	var all []rune
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if unicode.In(r, unicode.Cc, unicode.Cf) || r == 0xFFFD {
			all = append(all, r)
		}
	}
	return all
}

// Row 7.
func TestControlAndFormatCharactersAreRefused(t *testing.T) {
	list := append(forbidden(), 0x2028, 0x2029)
	for _, r := range list {
		for _, field := range fields {
			// Line breaks of a body: \n is accepted below, the others are not decided.
			if field == "body" && (r == '\n' || r == '\r' || r == 0x2028 || r == 0x2029) {
				continue
			}
			got := content.Check(with(field, "Merhaba"+string(r)+"dünya"), both, "Herkese indirim gönder")
			if !has(got, field, "character") {
				t.Errorf("%s with %U: %+v, want character", field, r, got)
			}
		}
	}
}

// Row 7.
func TestABodyMayHoldLineBreaks(t *testing.T) {
	texts := with("body", "Merhaba {{first_name}},\n\nsizi bekliyoruz.\nSevgiler")
	if got := content.Check(texts, both, "Herkese indirim gönder"); len(got) != 0 {
		t.Errorf("got %+v, want it accepted", got)
	}
}

// Row 8.
func TestATextThatShowsNothingIsRefused(t *testing.T) {
	for _, text := range []string{"", " ", "     ", "\u00a0\u00a0", "\u3164", "\u2800\u2800", "\u200b\u200b"} {
		for _, field := range fields {
			got := content.Check(with(field, text), both, "Herkese indirim gönder")
			if !has(got, field, "empty") {
				t.Errorf("%s %q: %+v, want empty", field, text, got)
			}
		}
	}
	accepted(t, "{{first_name}}", "Herkese indirim gönder")
}

// Row 8.
func TestATemplateHasAtMost4000Characters(t *testing.T) {
	if content.MaxTemplate != 4000 {
		t.Fatalf("MaxTemplate = %d", content.MaxTemplate)
	}
	accepted(t, strings.Repeat("ş ", 2000), "Herkese indirim gönder")
	for _, field := range fields {
		got := content.Check(with(field, strings.Repeat("ş ", 2000)+"ş"), both, "Herkese indirim gönder")
		if !has(got, field, "size") {
			t.Errorf("%s of 4,001 characters: %+v, want size", field, got)
		}
	}
}

// Row 9.
func TestEveryChannelThatIsOnAndNoOtherHasItsText(t *testing.T) {
	all := content.Texts{SMS: plain, Subject: plain, Body: plain}
	for name, c := range map[string]struct {
		texts  content.Texts
		on     content.Channels
		fields []string // refused
	}{
		"both":                {all, both, nil},
		"sms":                 {content.Texts{SMS: plain}, smsOnly, nil},
		"email":               {content.Texts{Subject: plain, Body: plain}, emailOnly, nil},
		"sms off":             {all, emailOnly, []string{"sms"}},
		"email off":           {all, smsOnly, []string{"subject", "body"}},
		"subject, email off":  {content.Texts{SMS: plain, Subject: plain}, smsOnly, []string{"subject"}},
		"body, email off":     {content.Texts{SMS: plain, Body: plain}, smsOnly, []string{"body"}},
		"no sms":              {content.Texts{Subject: plain, Body: plain}, both, []string{"sms"}},
		"no subject":          {content.Texts{SMS: plain, Body: plain}, both, []string{"subject"}},
		"no body":             {content.Texts{SMS: plain, Subject: plain}, both, []string{"body"}},
		"nothing at all":      {content.Texts{}, both, []string{"sms", "subject", "body"}},
		"no text of the sms":  {content.Texts{}, smsOnly, []string{"sms"}},
		"no text of an email": {content.Texts{}, emailOnly, []string{"subject", "body"}},
	} {
		got := content.Check(c.texts, c.on, "Herkese indirim gönder")
		if len(c.fields) == 0 && len(got) != 0 {
			t.Errorf("%s: %+v, want accepted", name, got)
		}
		for _, field := range c.fields {
			if !has(got, field, "empty", "channel") {
				t.Errorf("%s: %+v, want %s refused", name, got, field)
			}
		}
		for _, p := range got {
			if !strings.Contains(strings.Join(c.fields, " "), p.Field) || p.Field == "" {
				t.Errorf("%s: %+v about a field that is right", name, p)
			}
		}
	}
}
