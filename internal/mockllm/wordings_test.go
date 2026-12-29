package mockllm_test

import (
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/segment"
)

// Rows 19 and 24: wordings that stopped most briefs of a set nobody had seen.
func TestMoreWaysToSayTheSame(t *testing.T) {
	bought := func(n int) segment.Condition { return days(segment.Purchased, segment.InLastDays, n) }
	notBought := func(n int) segment.Condition { return days(segment.Purchased, segment.NotInLastDays, n) }
	for brief, want := range map[string][]segment.Condition{
		// A period that stands apart from its condition.
		"Alışveriş yapan müşterilere (son 20 gün) indirim gönder": {bought(20)},
		"Sepetine ürün ekleyenlere mesaj gönder, son 5 gün":       {days(segment.CartAdded, segment.InLastDays, 5)},
		// "... olanlar" after any of the forms.
		"Son 45 gündür alışveriş yapmamış olanları geri kazanalım":           {notBought(45)},
		"Son 45 gün içinde sipariş vermiş olan tüm müşterilere mesaj gönder": {bought(45)},
		// Where people live.
		"Bursa'da yaşayıp son 60 günde alışveriş yapmış olanlara indirim gönder": {city("Bursa"), bought(60)},
		"Mersin'den olan müşterilere indirim gönder":                             {city("Mersin")},
		"Van ilinde ikamet eden müşterilere indirim gönder":                      {city("Van")},
		"Trabzon, Rize ve Ordu illerindeki müşterilere indirim gönder":           {city("Trabzon", "Rize", "Ordu")},
		"Hem İzmir'de yaşayan hem de en az 4 siparişi bulunan müşterilere indirim gönder": {
			city("İzmir"), total(segment.OrderCount, segment.AtLeast, 4, 0)},
		// Membership.
		"Üyeliği 1 yıldan eski olan müşterilere teşekkür gönder":     {days(segment.Registered, segment.NotInLastDays, 365)},
		"Üyeliği bir yılı aşmış müşterilere teşekkür gönder":         {days(segment.Registered, segment.NotInLastDays, 365)},
		"Kayıt olalı 6 aydan fazla olmuş müşterilere indirim gönder": {days(segment.Registered, segment.NotInLastDays, 180)},
		"Üyeliği son 45 gün içinde açılmış kişilere indirim gönder":  {days(segment.Registered, segment.InLastDays, 45)},
		"Kayıt tarihi son 3 gün olan müşterilere indirim gönder":     {days(segment.Registered, segment.InLastDays, 3)},
		// Orders and spending.
		"Sadece bir kez sipariş vermiş müşterilere indirim gönder":             {total(segment.OrderCount, segment.Equal, 1, 0)},
		"Şimdiye kadar 10.000 TL ve üzeri harcama yapmış müşterilere mesaj at": {total(segment.TotalSpent, segment.AtLeast, 1_000_000, 0)},
		"Toplam harcaması 250 TL'nin altında kalan müşterilere indirim gönder": {total(segment.TotalSpent, segment.Less, 25_000, 0)},
		"Harcaması son bir yılda 3 bin TL'yi geçenlere teşekkür gönder":        {total(segment.TotalSpent, segment.Greater, 300_000, 365)},
		"Bugüne kadar tek bir sipariş bile vermemiş kişilere indirim gönder":   {total(segment.OrderCount, segment.Equal, 0, 0)},
		"Son yarım yılda beş ve daha fazla sipariş veren müşterilere indirim gönder": {
			total(segment.OrderCount, segment.AtLeast, 5, 180)},
		"Son 3 ayda hiç sepete ürün eklememiş ve alışveriş de yapmamış olanlara indirim gönder": {
			days(segment.CartAdded, segment.NotInLastDays, 90), notBought(90)},
		// What is said about the message.
		"Bursa'daki müşterilere hafta sonu indirimini duyur":          {city("Bursa")},
		"Bursa'daki müşterilere bu akşam yılbaşı mesajı gönder":       {city("Bursa")},
		"Bursa'daki müşterilere yeni sezon indirimini duyuralım":      {city("Bursa")},
		"Bursa'daki müşterilere bayram kutlaması göndermek istiyoruz": {city("Bursa")},
		"Bursa'daki müşterilere e-posta hazırlanmasını rica ederim":   {city("Bursa")},
	} {
		wantSet(t, brief, want...)
	}
}

// Row 21: near those wordings, what is not one of them still gives no rule.
func TestWhatOnlyLooksLikeThoseWordings(t *testing.T) {
	for _, brief := range []string{
		"Alışveriş yapan müşterilere mesaj gönder (son 20 gün değil)",
		// The period may be that of the offer.
		"Sepetine ürün ekleyenlere indirim, son 3 gün",
		"Alışveriş yapan müşterilere kampanya, son 2 gün",
		"Alışveriş yapan müşterilere kupon gönder (son 20 gün)",
		"Alışveriş yapan müşterilere %10 gönder, son 2 gün",
		// What follows a label may say who.
		"Bursa'daki müşterilere mesaj gönder konu: indirim doktorlar alsın",
		"Bursa'daki müşterilere mesaj gönder, metin: öğrenciler gelsin",
		"Alışveriş yapan müşterilere son 5 gün geçerli indirim gönder",
		"Alışveriş yapan ve sepetine ürün ekleyen müşterilere mesaj gönder (son 20 gün)",
		"Bursa'dan ayrılan müşterilere indirim gönder",
		"Bursa'da yaşayıp taşınmış olanlara indirim gönder",
		"Bursa'dan sipariş veren müşterilere indirim gönder",
		"Üyeliği sona ermiş müşterilere indirim gönder",
		"Üyeliği son 45 gün içinde kapanmış kişilere indirim gönder",
		"Üyeliği bir yılı aşmamış müşterilere teşekkür gönder",
		"Kayıt tarihi 2024 olan müşterilere indirim gönder",
		"Harcaması son bir yılda düşen müşterilere indirim gönder",
		"Tek seferde sipariş vermiş müşterilere indirim gönder",
		"Tek siparişte 500 TL harcayan müşterilere indirim gönder",
		"Bu hafta alışveriş yapan müşterilere indirim gönder",
		"Bu akşam alışveriş yapanlara indirim gönder",
		"Hafta sonu alışveriş yapan müşterilere indirim gönder",
		"Yeni müşterilere indirim gönder",
		"Yeni sezondan alışveriş yapan müşterilere indirim gönder",
	} {
		for _, written := range variants(brief) {
			noRule(t, written)
		}
	}
}

// Row 23: what is asked about never hides a condition that was not read.
func TestAPeriodThatFitsTwoConditionsIsAsked(t *testing.T) {
	result, err := compose("Sepetine ürün ekleyen ve üye olan müşterilere mesaj gönder, son 20 gün")
	if err == nil && result.Kind == composer.Rule {
		t.Errorf("a rule: %s", conditionsOf(result.Rule))
	}
}

// Row 21: a question whose careless "Hayır" gives the opposite audience is not
// asked; the mock stops.
func TestLeavingPeopleOutIsNotAskedAbout(t *testing.T) {
	for _, brief := range []string{
		"Son 30 günde alışveriş yapanları atla",
		"Son 30 günde alışveriş yapan olanları atla",
		"Son 30 günde alışveriş yapanları ele, Bursa'daki müşterilere gönder",
		"Son 30 günde alışveriş yapanları sil, Bursa'daki müşterilere gönder",
		"Bursa'daki müşterileri es geç",
		"İlk kez alışveriş yapanlara indirim gönder",
		"İlk defa alışveriş yapanlara indirim gönder",
	} {
		if result, err := compose(brief); err == nil {
			t.Errorf("%s: %+v, want no rule and no question", brief, result)
		}
	}
}
