package composer_test

import (
	"slices"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/segment"
)

// Row 24: the same number of days, or "sonra", about something else settles
// nothing about who did not buy.
func TestWordsAboutSomethingElseSettleNoReading(t *testing.T) {
	cart := within(segment.CartAdded, segment.InLastDays, 30)
	same := all(t, cart, days(30))
	after := all(t, cart, segment.Condition{Field: segment.PurchasedAfterLastCart, Operator: segment.No})
	shared, late := []composer.Difference{{Code: composer.PeriodShared}}, []composer.Difference{{Code: composer.AfterLastCart}}
	for _, c := range []struct {
		brief string
		rule  segment.Rule
		want  []composer.Difference
	}{
		{"Son 30 günde sepetine ürün ekleyip almayanlara 30 gün geçerli kupon gönder", same, shared},
		{"Son 30 günde sepetine ürün ekleyip almayanlara 30 gün içinde kullanılacak %10 indirim", same, shared},
		{"Son 1 ayda sepetine ekleyip almayanlara, bu ay bitmeden", same, shared},
		{"Son 30 günde sepetine ürün ekleyip almayanlara, bayramdan sonra gönderilecek", after, late},
		{"Son 30 günde sepetine ürün ekleyip almayanlara indirim, sonrasında hatırlatma", after, late},
		{"Son 30 günde sepette ürünü bekleyenlere", after, late},

		{"Son 30 günde sepetine ekleyen ama 30 gündür almayanlara", same, nil},
		{"Son 30 günde sepetine ekleyen, son bir ayda da almayanlara", same, nil},
		{"Son 30 günde sepetine ekleyen ama 30 günden beri almayanlara", same, nil},
		{"Son 30 günde sepetine ekleyip sonra hiç sipariş vermeyenlere", after, nil},
		{"Son 30 günde sepetine ekleyip ardından alışverişi tamamlamamış olanlara", after, nil},
		{"Son 30 günde sepetine ekleyip o günden beri bir şey almamışlara", after, nil},
	} {
		if got := composer.Differences(c.brief, c.rule); !slices.Equal(got, c.want) {
			t.Errorf("%q: %v, want %v", c.brief, got, c.want)
		}
	}
}

// Row 22: a discount or an amount is no day of a date.
func TestADiscountIsNoDayOfThePeriod(t *testing.T) {
	first, last := november(15), november(20)
	rule := all(t, between(segment.CartAdded, segment.InDates, first, last), between(segment.Purchased, segment.NotInDates, first, last))
	want := []composer.Difference{{Code: composer.PeriodShared}}
	for _, gift := range []string{"%15 indirim", "15% indirim", "yüzde 15 indirim", "15 TL indirim", "15 lira indirim", "15₺ indirim"} {
		brief := "15-20 Kasım arasında sepetine ürün ekleyip almayanlara " + gift
		if got := composer.Differences(brief, rule); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", brief, got, want)
		}
	}
}
