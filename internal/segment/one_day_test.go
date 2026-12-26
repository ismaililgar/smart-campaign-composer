package segment_test

import (
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// Test 4: every sentence that takes a range.
func TestDescribeARangeOfOneDay(t *testing.T) {
	day := calendar.Date{Year: 2025, Month: time.November, Day: 5}
	same := day
	one := segment.DateRange{From: &day, To: &same}
	dated := func(f segment.Field) segment.Condition {
		c := cond(f, segment.AtLeast, segment.Number(3))
		c.Dates = &one
		return c
	}
	checkSentences(t, []sentenceCase{
		{cond(segment.CartAdded, segment.InDates, one), "5 Kasım 2025 tarihinde sepete ürün ekledi"},
		{cond(segment.CartAdded, segment.NotInDates, one), "5 Kasım 2025 tarihinde sepete ürün eklemedi"},
		{cond(segment.Purchased, segment.InDates, one), "5 Kasım 2025 tarihinde alışveriş yaptı"},
		{cond(segment.Purchased, segment.NotInDates, one), "5 Kasım 2025 tarihinde alışveriş yapmadı"},
		{dated(segment.OrderCount), "5 Kasım 2025 tarihinde sipariş sayısı: en az 3 adet"},
		{dated(segment.TotalSpent), "5 Kasım 2025 tarihinde harcama: en az 0,03 TL"},
		{dated(segment.LargestOrder), "5 Kasım 2025 tarihinde en yüksek tek sipariş: en az 0,03 TL"},
		{dated(segment.CartCount), "5 Kasım 2025 tarihinde sepete ekleme sayısı: en az 3 kez"},
	})
}
