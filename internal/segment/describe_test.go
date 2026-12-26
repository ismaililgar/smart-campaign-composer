package segment_test

import (
	"reflect"
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// sentence describes a single condition.
func sentence(t *testing.T, c segment.Condition) string {
	t.Helper()
	rule, err := segment.New(and(c))
	if err != nil {
		t.Fatalf("%s %s: %v", c.Field, c.Operator, err)
	}
	children := rule.Describe().Children
	if len(children) != 1 {
		t.Fatalf("%s %s: described as %+v, want one child", c.Field, c.Operator, rule.Describe())
	}
	return children[0].Text
}

type sentenceCase struct {
	condition segment.Condition
	want      string
}

func checkSentences(t *testing.T, cases []sentenceCase) {
	t.Helper()
	for _, c := range cases {
		if got := sentence(t, c.condition); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

// Test 15.
func TestDescribeCity(t *testing.T) {
	checkSentences(t, []sentenceCase{
		{cond(segment.City, segment.In, segment.Cities{"İstanbul", "Ankara"}), "Şehir: İstanbul veya Ankara"},
		{cond(segment.City, segment.In, segment.Cities{"İstanbul", "Ankara", "İzmir"}), "Şehir: İstanbul, Ankara veya İzmir"},
		{cond(segment.City, segment.In, segment.Cities{"İzmir"}), "Şehir: İzmir"},
		{cond(segment.City, segment.NotIn, segment.Cities{"İstanbul", "Ankara"}), "Şehir şunlardan biri değil: İstanbul, Ankara"},
	})
}

// Test 16.
func TestDescribeRecentEvents(t *testing.T) {
	days := segment.Number(30)
	checkSentences(t, []sentenceCase{
		{cond(segment.CartAdded, segment.InLastDays, days), "Son 30 günde sepete ürün ekledi"},
		{cond(segment.CartAdded, segment.NotInLastDays, days), "Son 30 günde sepete ürün eklemedi"},
		{cond(segment.Purchased, segment.InLastDays, days), "Son 30 günde alışveriş yaptı"},
		{cond(segment.Purchased, segment.NotInLastDays, days), "Son 30 günde alışveriş yapmadı"},
	})
}

// Test 17.
func TestDescribePurchaseAfterLastCart(t *testing.T) {
	checkSentences(t, []sentenceCase{
		{cond(segment.PurchasedAfterLastCart, segment.Yes, nil), "Son sepete eklemesinden sonra alışveriş yaptı"},
		{cond(segment.PurchasedAfterLastCart, segment.No, nil), "Sepete ürün ekledi ama son eklemesinden sonra alışveriş yapmadı"},
	})
}

// Test 18.
func TestDescribeOrderCount(t *testing.T) {
	three := segment.Number(3)
	checkSentences(t, []sentenceCase{
		{cond(segment.OrderCount, segment.Greater, three), "Tüm zamanlarda sipariş sayısı: 3 adetten fazla"},
		{cond(segment.OrderCount, segment.AtLeast, three), "Tüm zamanlarda sipariş sayısı: en az 3 adet"},
		{cond(segment.OrderCount, segment.Less, three), "Tüm zamanlarda sipariş sayısı: 3 adetten az"},
		{cond(segment.OrderCount, segment.AtMost, three), "Tüm zamanlarda sipariş sayısı: en fazla 3 adet"},
		{cond(segment.OrderCount, segment.Equal, three), "Tüm zamanlarda sipariş sayısı: tam 3 adet"},
		{period(segment.OrderCount, segment.AtLeast, three, 30), "Son 30 günde sipariş sayısı: en az 3 adet"},
		{cond(segment.OrderCount, segment.AtMost, segment.Number(1_000_000)), "Tüm zamanlarda sipariş sayısı: en fazla 1.000.000 adet"},
	})
}

// Test 19.
func TestDescribeTotalSpent(t *testing.T) {
	amount := segment.Number(123_456) // kuruş
	checkSentences(t, []sentenceCase{
		{cond(segment.TotalSpent, segment.AtLeast, amount), "Tüm zamanlarda harcama: en az 1.234,56 TL"},
		{cond(segment.TotalSpent, segment.AtLeast, segment.Number(500_000)), "Tüm zamanlarda harcama: en az 5.000,00 TL"},
		{cond(segment.TotalSpent, segment.Greater, amount), "Tüm zamanlarda harcama: 1.234,56 TL'den fazla"},
		{cond(segment.TotalSpent, segment.Less, amount), "Tüm zamanlarda harcama: 1.234,56 TL'den az"},
		{cond(segment.TotalSpent, segment.AtMost, amount), "Tüm zamanlarda harcama: en fazla 1.234,56 TL"},
		{cond(segment.TotalSpent, segment.Equal, segment.Number(5)), "Tüm zamanlarda harcama: tam 0,05 TL"},
		{period(segment.TotalSpent, segment.AtLeast, amount, 30), "Son 30 günde harcama: en az 1.234,56 TL"},
	})
}

// Test 20.
func TestDescribeRegistration(t *testing.T) {
	day := calendar.Date{Year: 2026, Month: time.January, Day: 1}
	checkSentences(t, []sentenceCase{
		{cond(segment.Registered, segment.OnOrAfter, day), "Kayıt tarihi: 1 Ocak 2026 veya sonrası"},
		{cond(segment.Registered, segment.OnOrBefore, day), "Kayıt tarihi: 1 Ocak 2026 veya öncesi"},
		{cond(segment.Registered, segment.OnOrBefore, calendar.Date{Year: 2028, Month: time.February, Day: 29}), "Kayıt tarihi: 29 Şubat 2028 veya öncesi"},
		{cond(segment.Registered, segment.InLastDays, segment.Number(90)), "Son 90 günde kayıt oldu"},
		{cond(segment.Registered, segment.NotInLastDays, segment.Number(90)), "Son 90 günde kayıt olmadı"},
	})
}

// Test 21.
func TestDescribeKeepsTheNesting(t *testing.T) {
	cart := cond(segment.CartAdded, segment.InLastDays, segment.Number(30))
	bought := cond(segment.Purchased, segment.InLastDays, segment.Number(30))
	city := cond(segment.City, segment.In, segment.Cities{"İzmir"})
	rule, err := segment.New(and(cart, or(bought, and(city)), bought))
	if err != nil {
		t.Fatal(err)
	}
	leaf := func(text string) segment.Description { return segment.Description{Text: text} }
	want := segment.Description{Text: "Tümü sağlanmalı", Children: []segment.Description{
		leaf("Son 30 günde sepete ürün ekledi"),
		{Text: "En az biri sağlanmalı", Children: []segment.Description{
			leaf("Son 30 günde alışveriş yaptı"),
			{Text: "Tümü sağlanmalı", Children: []segment.Description{leaf("Şehir: İzmir")}},
		}},
		leaf("Son 30 günde alışveriş yaptı"),
	}}
	if got := rule.Describe(); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}
