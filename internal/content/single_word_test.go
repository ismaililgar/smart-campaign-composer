package content_test

import "testing"

// 23, row 4: only the single word "altı" or "yüz" is doubtful whatever follows.
func TestALongerNumberThatStartsWithAltiOrYuzIsNotWarnedAbout(t *testing.T) {
	notWarned(t, "yüz on halı alanlara haber ver", "110 halı sizi bekliyor")
	notWarned(t, "altı yüz halı alanlara haber ver", "600 halı sizi bekliyor")
}

// 23, row 1: punctuation is no next word, also when both have the same.
func TestPunctuationAfterBothNumbersIsNoSameWord(t *testing.T) {
	warnedByWord(t, "Sayımız yedi, herkese duyur", "Sayınız 7, bekliyoruz", "7", "yedi")
}

// 23, row 4: "altı" by itself is doubtful also away from any amount.
func TestAltiAloneAwayFromAnAmountIsWarnedAbout(t *testing.T) {
	warnedByWord(t, "altı halı alanlara haber ver", "6 halı sizi bekliyor", "6", "altı")
}
