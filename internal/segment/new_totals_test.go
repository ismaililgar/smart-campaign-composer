package segment_test

import (
	"testing"

	"campaign-composer/internal/segment"
)

// Test 60.
func TestDescribeLargestOrder(t *testing.T) {
	thousandTL := segment.Number(100_000) // cents
	checkSentences(t, []sentenceCase{
		{cond(segment.LargestOrder, segment.AtLeast, thousandTL), "Tüm zamanlarda en yüksek tek sipariş: en az 1.000,00 TL"},
		{cond(segment.LargestOrder, segment.Greater, thousandTL), "Tüm zamanlarda en yüksek tek sipariş: 1.000,00 TL'den fazla"},
		{period(segment.LargestOrder, segment.Less, thousandTL, 45), "Son 45 günde en yüksek tek sipariş: 1.000,00 TL'den az"},
		{dated(cond(segment.LargestOrder, segment.AtMost, thousandTL), dates(firstOfNovember, nil)), "1 Kasım 2025 veya sonrasında en yüksek tek sipariş: en fazla 1.000,00 TL"},
	})
}

// Test 60.
func TestDescribeCartCount(t *testing.T) {
	three := segment.Number(3)
	checkSentences(t, []sentenceCase{
		{cond(segment.CartCount, segment.AtLeast, three), "Tüm zamanlarda sepete ekleme sayısı: en az 3 kez"},
		{cond(segment.CartCount, segment.Greater, three), "Tüm zamanlarda sepete ekleme sayısı: 3 kezden fazla"},
		{cond(segment.CartCount, segment.Less, three), "Tüm zamanlarda sepete ekleme sayısı: 3 kezden az"},
		{period(segment.CartCount, segment.AtMost, three, 45), "Son 45 günde sepete ekleme sayısı: en fazla 3 kez"},
		{dated(cond(segment.CartCount, segment.Equal, three), dates(nil, endOfNovember)), "30 Kasım 2025 veya öncesinde sepete ekleme sayısı: tam 3 kez"},
	})
}
