package content_test

import (
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/segment"
)

// Row 63: a number the brief writes in words may stand in digits in the text.
func TestADigitNumberThatTheBriefWritesInWordsIsAccepted(t *testing.T) {
	for _, c := range []struct{ brief, text string }{
		{"İki halı ve üzeri alanlara haber ver", "2 halı"},
		{"iki halı ve üzeri alanlara haber ver", "2 halı"},
		{"Üç gece kalanlara haber ver", "3 gece"},
		{"On iki kitap alanlara haber ver", "12 kitap"},
		{"Oniki kitap alanlara haber ver", "12 kitap"},
	} {
		accepted(t, c.text, c.brief)
	}
}

// Row 63.
func TestADigitNumberThatTheBriefsWordsDoNotSayIsRefused(t *testing.T) {
	for _, c := range []struct{ brief, text, found string }{
		{"İki halı ve üzeri alanlara haber ver", "3 halı", "3"},
		{"Üç gece kalanlara haber ver", "4 gece", "4"},
		{"On iki kitap alanlara haber ver", "13 kitap", "13"},
		{"On iki kitap alanlara haber ver", "2 kitap", "2"},
		{"On iki kitap alanlara haber ver", "10 kitap", "10"},
		{"Oniki kitap alanlara haber ver", "2 kitap", "2"},
		{"Herkese yüzde otuz indirim gönder", "Sizin için: 30", "30"},
		{"Herkese otuz lira indirim gönder", "Sizin için: 30", "30"},
		{"Herkese bir kampanya gönder", "Sizin için: 1", "1"},
		{"Kampanya iki gün sürecek, herkese gönder", "2 hafta", "2"},
	} {
		refused(t, c.text, c.brief, "number", c.found)
	}
}

// Row 63.
func TestANumberInWordsOfAConditionIsWarnedAboutInDigits(t *testing.T) {
	const brief = "İki sipariş veren müşterilere indirim gönder"
	rule := ruleOf(t, segment.Condition{Field: segment.OrderCount, Operator: segment.AtLeast, Value: segment.Number(2)})
	const text = "2 siparişinize teşekkürler"
	texts := content.Texts{SMS: text, Subject: text, Body: text}
	if got := content.Check(texts, both, brief); len(got) != 0 {
		t.Errorf("refused: %+v", got)
	}
	got := content.Warnings(texts, both, brief, rule)
	for _, field := range fields {
		if found := warned(got, field, "audience"); len(found) != 1 || found[0].Found != "2" {
			t.Errorf("%s: %+v, want one audience warning with 2", field, got)
		}
	}
}
