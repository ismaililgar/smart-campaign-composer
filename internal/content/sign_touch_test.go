package content_test

import "testing"

// 23: a "₺" or "%" between two numbers goes with the one it touches.
func TestASignGoesWithTheNumberItTouches(t *testing.T) {
	const first, percent = "İlk 100 ₺50 kazanır", "20% 3 gün geçerli"
	for _, c := range []struct{ brief, text string }{
		{first, "50 TL"},
		{first, "₺50"},
		{first, "100 kişi"},
		{percent, "%20"},
		{percent, "3 gün"},
	} {
		accepted(t, c.text, c.brief)
	}
	refused(t, "100 TL", first, "number", "100")
	refused(t, "%3 indirim", percent, "number", "3")
}

// 23: with a space on both sides, "₺" goes with the number before it and "%" with
// the next one, and signs that touch their numbers are read as before.
func TestASignBetweenTwoSpacesAndSignsThatTouchAreReadAsBefore(t *testing.T) {
	for _, c := range []struct{ brief, text string }{
		{"500 ₺ 3 gün geçerli", "500 TL"},
		{"500 ₺ 3 gün geçerli", "3 gün"},
		{"İlk 100 %20 kazanır", "%20"},
		{"İlk 100 % 20 kazanır", "%20"},
		{"₺ 500 alana", "500 TL"},
		{"20%-30% indirim", "%20"},
		{"20%-30% indirim", "%30"},
		{"500₺ ₺300", "500 TL"},
		{"500₺ ₺300", "300 TL"},
	} {
		accepted(t, c.text, c.brief)
	}
	refused(t, "3 TL", "500 ₺ 3 gün geçerli", "number", "3")
	refused(t, "%100", "İlk 100 %20 kazanır", "number", "100")
	refused(t, "%100", "İlk 100 % 20 kazanır", "number", "100")
}
