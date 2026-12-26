package segment_test

import (
	"fmt"
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// Test 53: the description says the number of days it was given.
func TestDescribeOtherNumbersOfDays(t *testing.T) {
	for _, days := range []int{7, 365} {
		n := segment.Number(days)
		last := fmt.Sprintf("Son %d günde ", days)
		checkSentences(t, []sentenceCase{
			{cond(segment.CartAdded, segment.InLastDays, n), last + "sepete ürün ekledi"},
			{cond(segment.Purchased, segment.NotInLastDays, n), last + "alışveriş yapmadı"},
			{cond(segment.Registered, segment.InLastDays, n), last + "kayıt oldu"},
			{period(segment.OrderCount, segment.AtLeast, segment.Number(3), days), last + "sipariş sayısı: en az 3 adet"},
			{period(segment.TotalSpent, segment.AtLeast, segment.Number(300), days), last + "harcama: en az 3,00 TL"},
		})
	}
}

// Test 53: every month by name.
func TestDescribeEveryMonth(t *testing.T) {
	for i, name := range []string{
		"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran",
		"Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık",
	} {
		day := calendar.Date{Year: 2026, Month: time.Month(i + 1), Day: 5}
		checkSentences(t, []sentenceCase{
			{cond(segment.Registered, segment.OnOrAfter, day), "Kayıt tarihi: 5 " + name + " 2026 veya sonrası"},
		})
	}
}
