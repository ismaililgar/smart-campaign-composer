package mockllm_test

import (
	"strings"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
)

var both = content.Channels{SMS: true, Email: true}

func all(texts content.Texts) []string { return []string{texts.SMS, texts.Subject, texts.Body} }

// Ticket 20, row 6.
func TestACloseToneSaysSenAndAnyOtherSiz(t *testing.T) {
	const brief = "Herkese %20 indirim gönder."
	for _, tone := range []string{"Samimi", "Sıcak", "Eğlenceli", "Enerjik", "İçten", "Neşeli", "Tatlı", "Samimi ama kısa", "Kısa ve samimi"} {
		for _, text := range all(written(t, brief+" "+tone+" olsun.", both)) {
			if !strings.Contains(text, "seni bekliyor") || strings.Contains(text, "sizi") {
				t.Errorf("%s: %q", tone, text)
			}
		}
	}
	for _, tone := range []string{"", " Resmi olsun.", " Kısa olsun.", " Saygılı olsun.", " Nazik olsun.", " Samimi ve resmi olsun."} {
		for _, text := range all(written(t, brief+tone, both)) {
			if !strings.Contains(text, "sizi bekliyor") || strings.Contains(text, "seni") {
				t.Errorf("%q: %q", tone, text)
			}
		}
	}
	// Also without a discount.
	if sms := written(t, "Herkese mesaj gönder. Samimi olsun.", both).SMS; !strings.Contains(sms, ", sana özel kampanyamız seni bekliyor.") {
		t.Error(sms)
	}
}

// Row 7: the occasion has a sentence of its own, after the greeting.
func TestTheOccasionIsNamed(t *testing.T) {
	for brief, want := range map[string]string{
		"Son 30 günde sepetine ürün ekleyen müşterilere %20 indirim gönder.":               "Sepetinize eklediklerinizi unutmayın. %20 indirim sizi bekliyor.",
		"Son 30 günde sepetine ürün ekleyen müşterilere %20 indirim gönder. Samimi olsun.": "Sepetine eklediklerini unutma! %20 indirim seni bekliyor.",
		"Son 60 günde alışveriş yapan müşterilere teşekkür mesajı gönder":                  "Bizi tercih ettiğiniz için teşekkür ederiz. Size özel kampanyamız sizi bekliyor.",
		"Son 14 günde kayıt olan müşterilere hoş geldin mesajı at":                         "Aramıza hoş geldiniz. Size özel kampanyamız sizi bekliyor.",
		"Bütün müşterilere yeni yıl kutlaması gönder.":                                     "Yeni yılınız kutlu olsun. Size özel kampanyamız sizi bekliyor.",
		// No occasion.
		"Herkese %20 indirim gönder": "%20 indirim sizi bekliyor.",
	} {
		texts := written(t, brief, both)
		if texts.SMS != "Merhaba {{first_name}}, "+want || !strings.Contains(texts.Body, "\n\n"+want+"\n\n") {
			t.Errorf("%q: %+v, want %q", brief, texts, want)
		}
	}
}

// Row 7: nobody is reminded of a cart they do not have.
func TestNoCartIsNamedToPeopleWithoutOne(t *testing.T) {
	for _, brief := range []string{
		"Son 30 günde sepetine ürün eklemeyen müşterilere %20 indirim gönder", "Herkese sepette %20 indirim gönder",
	} {
		for _, text := range all(written(t, brief, both)) {
			if strings.Contains(strings.ToLower(text), "sepet") {
				t.Errorf("%q: %q", brief, text)
			}
		}
	}
}

// Row 8: the sentence gives way before the code and the link do.
func TestTheOccasionGivesWayToTheLink(t *testing.T) {
	const cart = "Son 30 günde sepetine ürün ekleyen müşterilere "
	with, without := false, false
	for length := 4; length <= 60; length++ {
		link := "https://shop.com/" + strings.Repeat("a", length)
		alone := written(t, "Herkese BAHAR25 koduyla %100 indirim gönder "+link, content.Channels{SMS: true}).SMS
		sms := written(t, cart+"BAHAR25 koduyla %100 indirim gönder "+link, content.Channels{SMS: true}).SMS
		if n := longest(sms); n > content.MaxSMS {
			t.Errorf("%q has %d characters with the longest values", sms, n)
		}
		if strings.Contains(alone, link) != strings.Contains(sms, link) || !strings.Contains(sms, "BAHAR25") {
			t.Errorf("%q beside %q", sms, alone)
		}
		has := strings.Contains(sms, "Sepetinize")
		if !strings.Contains(alone, link) && !has {
			t.Errorf("%q gave up the sentence for nothing", sms)
		}
		with, without = with || has, without || !has
	}
	if !with || !without {
		t.Errorf("the sentence is there: %v; it gave way: %v", with, without)
	}
	for length := 3; length <= 20; length++ {
		brief := cart + strings.Repeat("A", length) + " koduyla indirim gönder"
		if result, _ := compose(brief); result.Kind != composer.Rule {
			continue
		}
		if sms := written(t, brief, content.Channels{SMS: true}).SMS; longest(sms) > content.MaxSMS {
			t.Errorf("%q has %d characters", sms, longest(sms))
		}
	}
}

// Row 8: the longest sentence with the longest code and no discount.
func TestTheOccasionGivesWayToALongCode(t *testing.T) {
	const thanks = "teşekkür ederiz"
	for length, has := range map[int]bool{3: true, 20: false} {
		brief := "Herkese teşekkür mesajı gönder " + strings.Repeat("A", length) + " koduyla"
		sms := written(t, brief, content.Channels{SMS: true}).SMS
		if longest(sms) > content.MaxSMS || strings.Contains(sms, thanks) != has || !strings.Contains(sms, "Kod: AAA") {
			t.Errorf("%q: %q has %d characters with the longest values", brief, sms, longest(sms))
		}
	}
}
