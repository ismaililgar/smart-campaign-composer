package mockllm_test

import (
	"fmt"
	"testing"

	"campaign-composer/internal/segment"
)

const (
	cartAdded  = segment.CartAdded
	purchased  = segment.Purchased
	registered = segment.Registered
	orders     = segment.OrderCount
	money      = segment.TotalSpent
	within     = segment.InLastDays
	notWithin  = segment.NotInLastDays
)

// Row 19: every unit in every way it is written.
func TestEveryUnitOfAPeriod(t *testing.T) {
	for written, n := range map[string]int{
		"son 5 günde": 5, "son 5 gün içinde": 5,
		"son 2 haftada": 14, "son 2 hafta içinde": 14, "son bir haftada": 7, "son iki hafta içinde": 14,
		"son 6 ayda": 180, "son 6 ay içinde": 180, "son 1 ayda": 30,
		"son 1 yılda": 365, "son 2 yıl içinde": 730, "son bir yılda": 365,
		"son 48 saatte": 2, "son 48 saat içinde": 2,
	} {
		wantSet(t, written+" alışveriş yapan müşterilere indirim gönder", days(purchased, within, n))
		wantSet(t, written+" sepetine ürün ekleyen müşterilere indirim gönder", days(cartAdded, within, n))
	}
	for written, n := range map[string]int{
		"son 30 gündür": 30, "son 2 haftadır": 14, "son 3 aydır": 90, "son 1 yıldır": 365,
		"30 gündür": 30, "3 haftadır": 21, "6 aydır": 180, "1 yıldır": 365,
	} {
		wantSet(t, written+" alışveriş yapmayan müşterilere indirim gönder", days(purchased, notWithin, n))
		wantSet(t, written+" sipariş vermeyen müşterilere indirim gönder", days(purchased, notWithin, n))
	}
}

// Row 19: the number words.
func TestNumbersInTurkishWords(t *testing.T) {
	for written, n := range map[string]int{
		"bir": 1, "iki": 2, "üç": 3, "dört": 4, "beş": 5, "altı": 6, "yedi": 7, "sekiz": 8, "dokuz": 9,
		"on": 10, "yirmi": 20, "otuz": 30, "kırk": 40, "elli": 50, "altmış": 60, "yetmiş": 70,
		"seksen": 80, "doksan": 90, "yüz": 100, "bin": 1000,
		"on beş": 15, "kırk beş": 45, "yüz yirmi": 120, "iki yüz": 200, "bin beş yüz": 1500,
		"üç bin altı yüz elli": 3650,
	} {
		wantSet(t, "son "+written+" günde alışveriş yapan müşterilere indirim gönder", days(purchased, within, n))
	}
	for written, lira := range map[string]int{
		"10 bin": 10_000, "on bin": 10_000, "bin": 1000, "bin beş yüz": 1500, "iki yüz elli": 250,
		"yüz bin": 100_000,
	} {
		wantSet(t, written+" TL'den fazla harcayan müşterilere indirim gönder",
			total(money, segment.Greater, lira*100, 0))
	}
	wantSet(t, "En az yirmi bir sipariş veren müşterilere indirim gönder", total(orders, segment.AtLeast, 21, 0))
}

// Row 19: the limits of a period, in every unit.
func TestLimitsOfAPeriod(t *testing.T) {
	for written, n := range map[string]int{
		"son 1 günde": 1, "son 3650 günde": 3650, "son 521 haftada": 3647, "son 121 ayda": 3630, "son 10 yılda": 3650,
	} {
		wantSet(t, written+" alışveriş yapan müşterilere indirim gönder", days(purchased, within, n))
	}
	for _, written := range []string{
		"son 0 günde", "son 3651 günde", "son 0 haftada", "son 522 haftada", "son 0 ayda", "son 122 ayda",
		"son 11 yılda", "son 0 yılda", "11 yıldır", "son on bin günde", "son 100000000000000000000 günde",
		"son 100000000000000000 yılda",
	} {
		for _, verb := range []string{"alışveriş yapmayan", "sepetine ürün ekleyen", "kayıt olan"} {
			noRule(t, written+" "+verb+" müşterilere indirim gönder")
		}
	}
}

// Row 19: every verb form of the cart and of a purchase.
func TestEveryVerbForm(t *testing.T) {
	for _, f := range []struct {
		condition segment.Condition
		verbs     []string
	}{
		{days(cartAdded, within, 7), []string{"sepetine ürün ekleyen", "sepete ürün eklemiş", "sepete ürün atan",
			"sepetine ürün koyan", "sepetini dolduran"}},
		{days(cartAdded, notWithin, 7), []string{"sepetine ürün eklemeyen", "sepete ürün eklememiş"}},
		{days(purchased, within, 7), []string{"alışveriş yapan", "alışveriş yapmış", "sipariş veren",
			"sipariş vermiş", "satın alan"}},
		{days(purchased, notWithin, 7), []string{"alışveriş yapmayan", "alışveriş yapmamış", "sipariş vermeyen",
			"sipariş vermemiş", "satın almayan", "satın almamış"}},
	} {
		for _, verb := range f.verbs {
			wantSet(t, "son 7 günde "+verb+" müşterilere indirim gönder", f.condition)
			wantSet(t, "son 7 günde "+verb+" olanlara indirim gönder", f.condition)
		}
	}
	for _, verb := range []string{"sepetine ürün ekleyip", "sepete ürün atıp"} {
		wantSet(t, "son 7 günde "+verb+" son 7 günde alışveriş yapmayan müşterilere indirim gönder",
			days(cartAdded, within, 7), days(purchased, notWithin, 7))
	}
}

// Row 19: number of orders, alone without a period.
func TestEveryComparisonOfOrders(t *testing.T) {
	for written, c := range map[string]segment.Condition{
		"5'ten fazla sipariş veren":       total(orders, segment.Greater, 5, 0),
		"5'ten fazla siparişi olan":       total(orders, segment.Greater, 5, 0),
		"en az iki sipariş veren":         total(orders, segment.AtLeast, 2, 0),
		"en az 3 sipariş vermiş":          total(orders, segment.AtLeast, 3, 0),
		"3 veya daha fazla sipariş veren": total(orders, segment.AtLeast, 3, 0),
		"2'den az siparişi olan":          total(orders, segment.Less, 2, 0),
		"en fazla 1 siparişi olan":        total(orders, segment.AtMost, 1, 0),
		"sadece bir kez alışveriş yapmış": total(orders, segment.Equal, 1, 0),
		"en az bir siparişi bulunan":      total(orders, segment.AtLeast, 1, 0),
	} {
		wantSet(t, written+" müşterilere indirim gönder", c)
		wantSet(t, "Ankara'daki "+written+" müşterilere indirim gönder", city("Ankara"), c)
	}
}

// Row 19: spending, in cents.
func TestEveryComparisonOfSpending(t *testing.T) {
	for written, c := range map[string]segment.Condition{
		"5.000 TL'den fazla harcamış":            total(money, segment.Greater, 500_000, 0),
		"5.000 TL'den fazla harcayan":            total(money, segment.Greater, 500_000, 0),
		"1.000 TL üzeri harcayan":                total(money, segment.Greater, 100_000, 0),
		"toplam harcaması 3000 TL'yi aşan":       total(money, segment.Greater, 300_000, 0),
		"harcaması 500 TL'nin altında olan":      total(money, segment.Less, 50_000, 0),
		"toplam harcaması 5000 TL'yi geçmeyen":   total(money, segment.AtMost, 500_000, 0),
		"son 90 günde 1.000 TL üzeri harcayan":   total(money, segment.Greater, 100_000, 90),
		"son 6 ayda 2.000 TL'den fazla harcayan": total(money, segment.Greater, 200_000, 180),
	} {
		wantSet(t, written+" müşterilere indirim gönder", c)
	}
}

// Row 19: registration.
func TestRegistration(t *testing.T) {
	for _, verb := range []string{"kayıt olan", "üye olan", "kaydolan"} {
		wantSet(t, "son 30 günde "+verb+" müşterilere indirim gönder", days(registered, within, 30))
		wantSet(t, "son 2 ayda "+verb+" Ankara'daki müşterilere indirim gönder",
			days(registered, within, 60), city("Ankara"))
	}
	wantSet(t, "1 yıldan uzun süredir üye olanlara teşekkür mesajı gönder", days(registered, notWithin, 365))
}

// Row 20.
func TestNeverOrderedAndOrderedBefore(t *testing.T) {
	never := total(orders, segment.Equal, 0, 0)
	for _, written := range []string{
		"hiç sipariş vermemiş", "henüz alışveriş yapmamış", "hiç alışveriş yapmamış", "daha önce hiç sipariş vermemiş",
	} {
		wantSet(t, written+" müşterilere indirim gönder", never)
		wantSet(t, "İstanbul'daki "+written+" müşterilere indirim gönder", city("İstanbul"), never)
	}
	for _, written := range []string{"daha önce sipariş vermiş", "daha önce alışveriş yapmış"} {
		wantSet(t, written+" müşterilere indirim gönder", total(orders, segment.AtLeast, 1, 0))
	}
	// With a period it is that period, not never.
	for written, n := range map[string]int{
		"son 90 günde hiç sipariş vermeyen": 90, "son 120 gündür hiç sipariş vermeyen": 120,
		"son 3 ayda hiç alışveriş yapmayan": 90,
	} {
		wantSet(t, written+" müşterilere indirim gönder", days(purchased, notWithin, n))
	}
	for p, n := range map[string]int{"son 30 günde": 30, "son 1 yılda": 365} {
		wantSet(t, fmt.Sprintf("daha önce sipariş vermiş, %s sipariş vermeyen müşterilere indirim gönder", p),
			total(orders, segment.AtLeast, 1, 0), days(purchased, notWithin, n))
	}
}
