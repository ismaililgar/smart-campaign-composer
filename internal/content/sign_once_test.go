package content_test

import "testing"

// 23: a "₺" or "%" that belongs to the number before it is not read for the next
// one too.
func TestASignOfTheNumberBeforeIsNotReadAgain(t *testing.T) {
	for _, c := range []struct{ brief, text, found string }{
		{"Son fiyat 500₺ 3 gün geçerli", "3 TL", "3"},
		{"Son fiyat 500₺ 3 gün geçerli", "₺3", "3"},
		{"500₺ altı ürünleri duyur", "6 TL indirim", "6"},
		{"500₺ altı ürünleri duyur", "₺6 sizin", "6"},
		{"500 ₺ altı ürünleri duyur", "6 TL indirim", "6"},
		{"500 ₺ altı ürünleri duyur", "₺6 sizin", "6"},
		{"20% altı ürünler", "%6 indirim", "6"},
	} {
		refused(t, c.text, c.brief, "number", c.found)
	}
}

// 23: what the brief does say stays accepted, also where signs follow each other.
func TestASignStillBelongsToItsOwnNumber(t *testing.T) {
	const first = "Son fiyat 500₺ 3 gün geçerli"
	for _, c := range []struct{ brief, text string }{
		{first, "500 TL"},
		{first, "500₺"},
		{first, "₺500"},
		{first, "3 gün"},
		// The text is read the same way.
		{first, "500₺ 3 gün geçerli"},
		{"₺500 ₺300 seçenekleri duyur", "₺500"},
		{"₺500 ₺300 seçenekleri duyur", "₺300"},
		{"%20 %30 seçenekleri duyur", "%20"},
		{"%20 %30 seçenekleri duyur", "%30"},
		{"%20 indirim gönder", "%20 indirim"},
	} {
		accepted(t, c.text, c.brief)
	}
}
