package mockllm_test

import (
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/segment"
)

const (
	noOrder = "Hiç sipariş vermemiş ve "
	offered = " müşterilere %20 indirim gönder"
)

// Ticket 20, row 1: nobody without an order has bought something.
func TestNoOrderBesideAPurchaseGivesNoRule(t *testing.T) {
	for _, bought := range []string{
		"toplam 1.000 TL'den fazla harcamış", "toplam en az 1.000 TL harcamış", "toplam tam 500 TL harcamış",
		"son 90 günde en az 1.000 TL harcamış", "son 30 günde alışveriş yapan", "son 30 günde sipariş veren",
	} {
		for _, brief := range variants(noOrder + bought + offered) {
			noRule(t, brief)
		}
	}
	noRule(t, "Son 30 günde alışveriş yapan ve hiç sipariş vermemiş"+offered)
}

// Row 1: "never" may also be the answer to a question.
func TestNeverAsAnAnswerBesideASumGivesNoRule(t *testing.T) {
	brief := "Toplam en az 1.000 TL harcayan ve son 30 günde sepetine ürün ekleyip alışveriş yapmayan" + offered
	q := ask(t, brief, composer.AskMeaning)
	if result, _ := composeWith(brief, typed(q, "hiç alışveriş yapmayanlar")); result.Kind == composer.Rule {
		t.Errorf("a rule: %s", conditionsOf(result.Rule))
	}
	rule(t, brief, []segment.Condition{total(segment.TotalSpent, segment.AtLeast, 100_000, 0), cart30, sinceCart},
		typed(q, "sepetten sonra almayanlar"))
}

// Row 2.
func TestNoOrderWithoutAPurchaseIsStillARule(t *testing.T) {
	never := total(segment.OrderCount, segment.Equal, 0, 0)
	wantSet(t, "Hiç sipariş vermemiş"+offered, never)
	wantSet(t, noOrder+"toplam 1.000 TL'den az harcamış"+offered, never, total(segment.TotalSpent, segment.Less, 100_000, 0))
	wantSet(t, noOrder+"toplam en fazla 1.000 TL harcamış"+offered, never, total(segment.TotalSpent, segment.AtMost, 100_000, 0))
	wantSet(t, noOrder+"son 30 günde sepetine ürün ekleyen"+offered, never, cart30)
}
