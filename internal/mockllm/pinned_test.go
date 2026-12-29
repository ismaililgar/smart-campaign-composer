package mockllm_test

import (
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/segment"
)

// Each of these tests protects what a planted fault showed to be unprotected.
// All but TestANounOfTheMessageMaySayWhichPeople passed from the start.

// Row 22, outcome 5: the option the marketer reads is the rule they get.
func TestAnOptionGivesWhatItSays(t *testing.T) {
	q := ask(t, caseBrief, composer.AskMeaning)
	for option, want := range map[string]segment.Condition{
		"Son 30 günde hiç alışveriş yapmadı":              days(segment.Purchased, segment.NotInLastDays, 30),
		"Sepete son eklemesinden sonra alışveriş yapmadı": sinceCart,
	} {
		rule(t, caseBrief, []segment.Condition{inCity, cart30, want}, composer.Answer{Question: q.Text(), Text: option})
	}

	const shared = "Son 30 günde sepetine ürün ekleyen ve en az 3 sipariş veren müşterilere indirim gönder"
	q = ask(t, shared, composer.AskPeriod)
	for option, period := range map[string]int{"Son 30 günde": 30, "Tüm zamanlarda": 0} {
		rule(t, shared, []segment.Condition{cart30, total(segment.OrderCount, segment.AtLeast, 3, period)},
			composer.Answer{Question: q.Text(), Text: option})
	}
}

// Rows 21 and 23: none of these gives a rule or a question that hides what was
// not read.
func TestWhatMayBeLostStopsTheBrief(t *testing.T) {
	for _, brief := range []string{
		// Two lists of people.
		"İstanbul'daki müşterilere ve son 30 günde alışveriş yapanlara mesaj gönder",
		"Son 30 günde alışveriş yapanlara ve İstanbul'daki müşterilere mesaj gönder",
		// More unknown words than can be asked about.
		"Bursa'daki müşterilere pembe mavi yeşil sarı mesaj gönder",
		// Negatives.
		"Bursa'daki mesajı okumamış müşterilere indirim gönder",
		"Bursa'daki aramayan müşterilere indirim gönder",
		"Bursa'daki müşterilere mesaj gönder, mail açmayıp duran olsun",
		// A period that fits two conditions: neither may take it silently.
		"Sepetine ürün ekleyen ve üye olan müşterilere mesaj gönder, son 20 gün",
		// People described in quotation marks.
		"Bursa'daki \"altın kart\" müşterilerine mesaj gönder",
	} {
		if result, err := compose(brief); err == nil {
			t.Errorf("%s: %q %s %+v, want it to stop", brief, result.Kind, conditionsOf(result.Rule), result.Questions)
		}
	}
}

// Row 23: who has a coupon is not what is sent.
func TestWhoHasACouponIsAskedAbout(t *testing.T) {
	q := ask(t, "Bursa'daki kuponu olan müşterilere mesaj gönder", composer.AskWord)
	if q.Phrase != "kuponu" {
		t.Errorf("asks about %q", q.Phrase)
	}
}

// Row 21, outcome 5: "kampanya müşterileri" are some of the people, not all.
func TestANounOfTheMessageMaySayWhichPeople(t *testing.T) {
	for _, noun := range []string{"kampanya", "indirim", "kupon", "hediye", "mesaj", "sms", "mail", "e-posta",
		"fırsat", "hatırlatma", "teşekkür", "kargo", "mağaza", "bayram", "ücretsiz kargo", "%20 indirim", "yeni ürün"} {
		for _, people := range []string{"müşterilerine", "kullanıcılarına", "müşterilerini", "üyelerine"} {
			noRule(t, "Bursa'daki "+noun+" "+people+" mesaj gönder")
		}
	}
	// What comes before the people without saying which.
	wantSet(t, "Bursa müşterilerine indirim gönder", city("Bursa"))
	wantSet(t, "Tüm Bursa müşterilerine mesaj gönder", city("Bursa"))
	wantSet(t, "Bursa'daki müşterilere indirim mesajı gönder", city("Bursa"))
}

// Row 23: with too many unknown words for questions, the first one is named.
func TestTooManyUnknownWordsNameOne(t *testing.T) {
	stopped(t, "Bursa'daki müşterilere pembe mavi yeşil sarı mesaj gönder")
}

// Row 21, outcome 5: the same for a greeting and a language.
func TestAGreetingOrALanguageMaySayWhichPeople(t *testing.T) {
	for _, words := range []string{"hoş geldin", "hoşgeldin", "Türkçe", "son şans", "geçmiş olsun"} {
		noRule(t, "Bursa'daki "+words+" müşterilerine mesaj gönder")
	}
}
