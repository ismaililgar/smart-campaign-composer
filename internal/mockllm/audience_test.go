package mockllm_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/segment"
)

// phrase is one condition as written in a brief.
type phrase struct {
	written   string // up to the noun it describes
	condition segment.Condition
}

var everyonePhrases = []string{
	"herkese",
	"tüm müşterilere", "tüm müşterilerimize", "tüm kullanıcılara", "tüm kullanıcılarımıza", "tüm kişilere",
	"bütün müşterilere", "bütün müşterilerimize", "bütün kullanıcılara", "bütün kullanıcılarımıza", "bütün kişilere",
}

var (
	livesIn = phrase{"Ankara'daki", city("Ankara")}
	carted  = phrase{"son 30 günde sepetine ürün ekleyen", days(segment.CartAdded, segment.InLastDays, 30)}
	bought  = phrase{"son 15 günde alışveriş yapan", days(segment.Purchased, segment.InLastDays, 15)}
	ordered = phrase{"en az 3 sipariş veren", total(segment.OrderCount, segment.AtLeast, 3, 0)}
	lately  = phrase{"son 90 günde en az 3 sipariş veren", total(segment.OrderCount, segment.AtLeast, 3, 90)}
	spent   = phrase{"en az 500 TL harcayan", total(segment.TotalSpent, segment.AtLeast, 50_000, 0)}
	inAll   = phrase{"toplam en az 500 TL harcayan", total(segment.TotalSpent, segment.AtLeast, 50_000, 0)}
	paid    = phrase{"son 60 günde en az 500 TL harcayan", total(segment.TotalSpent, segment.AtLeast, 50_000, 60)}
)

func refused(t *testing.T, brief string) {
	t.Helper()
	result, err := compose(brief)
	_, ok := result.Rule.Root()
	if !errors.Is(err, llm.ErrNotRecognized) || ok {
		t.Errorf("%q: %q %+v %v, want not recognized", brief, result.Kind, result.Rule.Describe(), err)
	}
}

// Test 21: everyone beside a condition is an audience of its own.
func TestEveryoneBesideAConditionIsNotRecognized(t *testing.T) {
	for _, everyone := range everyonePhrases {
		for _, p := range []phrase{livesIn, carted, bought, ordered, spent} {
			for _, between := range []string{" ve ", ", "} {
				refused(t, p.written+" müşterilere"+between+everyone+" indirim gönder.")
				refused(t, everyone+between+p.written+" müşterilere indirim gönder.")
			}
		}
	}
}

// Test 20: the noun that a condition describes may be everyone.
func TestEveryoneAsTheNounOfAConditionIsRecognized(t *testing.T) {
	for _, everyone := range everyonePhrases {
		for _, p := range []phrase{livesIn, carted, bought, ordered, spent} {
			wantConditions(t, p.written+" "+everyone+" indirim gönder.", p.condition)
		}
		for _, verb := range []string{"yaşayan", "oturan"} {
			wantConditions(t, "Ankara'da "+verb+" "+everyone+" indirim gönder.", livesIn.condition)
		}
		wantConditions(t, "Ankara'da yaşayan ve son 15 günde alışveriş yapan "+everyone+" indirim gönder.",
			livesIn.condition, bought.condition)
	}
}

// Test 21. Row 23: a total without a period after a condition with one may
// share it, so it is asked.
func TestATotalThatMayShareAPeriodIsAsked(t *testing.T) {
	for _, before := range []phrase{carted, bought, lately, paid} {
		for _, after := range []phrase{ordered, spent, inAll} {
			if after.condition.Field == before.condition.Field {
				continue // the same field twice
			}
			shared := after.condition
			shared.LastDays = before.condition.LastDays
			if shared.LastDays == nil {
				n := int(before.condition.Value.(segment.Number))
				shared.LastDays = &n
			}
			for _, between := range []string{" ve ", ", ", ", Ankara'da yaşayan ve "} {
				brief := before.written + between + after.written + " müşterilere indirim gönder."
				others := []segment.Condition{before.condition}
				if strings.Contains(between, "Ankara") {
					others = append(others, city("Ankara"))
				}
				optionRules(t, brief, ask(t, brief, composer.AskPeriod), []string{
					joined(append(slices.Clone(others), shared)),
					joined(append(slices.Clone(others), after.condition)),
				})
			}
		}
	}
}

// Test 20: the periods that leave no doubt.
func TestTotalsWhosePeriodsAreClearAreRecognized(t *testing.T) {
	accept := func(first, second phrase) {
		t.Helper()
		if first.condition.Field == second.condition.Field {
			return
		}
		wantConditions(t, first.written+" ve "+second.written+" müşterilere indirim gönder.",
			first.condition, second.condition)
	}
	totals := []phrase{ordered, spent, inAll}
	// The total without a period comes first.
	for _, first := range totals {
		for _, second := range []phrase{carted, bought, lately, paid} {
			accept(first, second)
		}
	}
	// Both totals have their own period.
	accept(lately, paid)
	accept(paid, lately)
	// Neither has one.
	for _, first := range totals {
		for _, second := range totals {
			accept(first, second)
		}
	}
	// The condition before has none.
	for _, second := range totals {
		accept(livesIn, second)
	}
}
