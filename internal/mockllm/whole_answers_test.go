package mockllm_test

import (
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/segment"
)

// Ticket 20, row 3: an answer may name the people again.
func TestAnAnswerInAWholeSentenceIsUnderstood(t *testing.T) {
	cart := "Sepetine ürün ekleyen müşterilere SMS gönder"
	q := ask(t, cart, composer.AskPeriod)
	for _, written := range variants("Son 30 günde sepetine ürün ekleyenler") {
		rule(t, cart, []segment.Condition{cart30}, typed(q, written))
	}
	bought := "Alışveriş yapan müşterilere SMS gönder"
	q = ask(t, bought, composer.AskPeriod)
	for _, written := range []string{"son 30 günde alışveriş yapanlar", "Son 30 günde sipariş verenler."} {
		rule(t, bought, []segment.Condition{days(segment.Purchased, segment.InLastDays, 30)}, typed(q, written))
	}
	joinedUs := "Kayıt olan müşterilere SMS gönder"
	q = ask(t, joinedUs, composer.AskPeriod)
	rule(t, joinedUs, []segment.Condition{days(segment.Registered, segment.InLastDays, 30)},
		typed(q, "son 30 günde kayıt olanlar"))

	q = ask(t, caseBrief, composer.AskMeaning)
	for written, want := range map[string]segment.Condition{
		"Son kez sepete ekledikten sonra sipariş vermemiş olanlar":    sinceCart,
		"Sepete son ürün eklemesinden sonra sipariş vermemiş olanlar": sinceCart,
		"Son 60 gün içinde hiç sipariş vermemiş olanlar":              days(segment.Purchased, segment.NotInLastDays, 60),
	} {
		for _, v := range variants(written) {
			rule(t, caseBrief, []segment.Condition{inCity, cart30, want}, typed(q, v))
		}
	}
}

// Row 4: an answer with more in it, or about something else, is asked again.
func TestAWholeSentenceWithMoreInItIsAskedAgain(t *testing.T) {
	again := func(brief string, kind composer.QuestionKind, texts ...string) {
		t.Helper()
		q := ask(t, brief, kind)
		for _, text := range texts {
			if result, err := composeWith(brief, typed(q, text)); err != nil || result.Kind != composer.Question {
				t.Errorf("%q answered %q: %q %s %v", brief, text, result.Kind, conditionsOf(result.Rule), err)
			}
		}
	}
	again("Sepetine ürün ekleyen müşterilere SMS gönder", composer.AskPeriod,
		"son 30 günde alışveriş yapanlar", "son 30 günde kayıt olanlar", "son 30 günde sepetine ürün eklemeyenler",
		"son 30 günde sepetine ürün ekleyenler ve İzmir'de yaşayanlar", "son 30 günde İzmir'de sepetine ürün ekleyenler")
	again("Alışveriş yapmayan müşterilere SMS gönder", composer.AskPeriod, "son 30 günde alışveriş yapanlar")
	again(caseBrief, composer.AskMeaning, "son kez sepete ekledikten sonra sipariş vermiş olanlar",
		"son kez sepete ekledikten sonra sipariş vermemiş kadınlar")
}

// Row 5.
func TestAGreetingForTheNewYearIsNoCondition(t *testing.T) {
	for _, brief := range variants("Bütün müşterilere yeni yıl kutlaması gönder. Metinler Türkçe olsun.") {
		result, err := compose(brief)
		if err != nil || conditionsOf(result.Rule) != "everyone" || !result.Turkish {
			t.Errorf("%q: %q %s %v", brief, result.Kind, conditionsOf(result.Rule), err)
		}
	}
	wantSet(t, "Bursa'daki müşterilere yeni yıl mesajı gönder", city("Bursa"))
	for _, brief := range []string{"Yeni yıl müşterilerine indirim gönder", "Bursa'daki yeni yıl müşterilerine indirim gönder",
		"Bursa'daki müşterilere yeni yıl gönder"} {
		noRule(t, brief)
	}
}
