package content_test

import "testing"

// Row 4 and S4: percentages match percentages and amounts match amounts; a
// bare number matches only a number that is neither.
func TestABareNumberIsNotTakenFromAPercentageOrAnAmount(t *testing.T) {
	for _, brief := range []string{
		"Herkese %30 indirim gönder", "Herkese yüzde 30 indirim gönder", "Herkese 30 TL çek gönder",
		"Herkese ₺30 çek gönder",
	} {
		for _, text := range []string{"30 ürün sizi bekliyor", "Sizin için: 30"} {
			refused(t, text, brief, "number", "30")
		}
	}
}

// Row 4 and S4.
func TestABareNumberOfTheBriefIsAccepted(t *testing.T) {
	for _, brief := range []string{
		"Son 30 günde alışveriş yapanlara indirim gönder", "Herkese indirim gönder, 30 kişi kazanacak",
	} {
		accepted(t, "30 ürün sizi bekliyor", brief)
		accepted(t, "Sizin için: 30", brief)
	}
	accepted(t, "15 Ocak'a kadar geçerli", "Herkese 15 Ocak'a kadar indirim gönder")
	accepted(t, "15 Ocak", "Herkese indirim gönder, son gün 15 Ocak")
}
