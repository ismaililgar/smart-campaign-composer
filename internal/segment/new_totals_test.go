package segment_test

import (
	"testing"

	"campaign-composer/internal/segment"
)

// Test 60.
func TestDescribeLargestOrder(t *testing.T) {
	thousandTL := segment.Number(100_000) // kuruş
	checkSentences(t, []sentenceCase{
		{cond(segment.LargestOrder, segment.AtLeast, thousandTL), "Tüm zamanlarda en yüksek tek sipariş: en az 1.000,00 TL"},
		{cond(segment.LargestOrder, segment.Greater, thousandTL), "Tüm zamanlarda en yüksek tek sipariş: 1.000,00 TL'den fazla"},
		{period(segment.LargestOrder, segment.Less, thousandTL, 45), "Son 45 günde en yüksek tek sipariş: 1.000,00 TL'den az"},
		{dated(cond(segment.LargestOrder, segment.AtMost, thousandTL), dates(firstOfNovember, nil)), "1 Kasım 2025 veya sonrasında en yüksek tek sipariş: en fazla 1.000,00 TL"},
	})
}
