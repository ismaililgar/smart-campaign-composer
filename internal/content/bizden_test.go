package content_test

import (
	"slices"
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/segment"
)

// Row B15: "bizden" gives something away, unless it says where was bought. The
// first sentence is of the first run of the eval.
func TestWhatWasBoughtFromUsIsNoPromise(t *testing.T) {
	for _, text := range []string{
		"Bugüne kadar bizden yaptığınız alışverişler için içtenlikle teşekkür ederiz.",
		"Bizden aldığınız ürünler için teşekkürler",
		"BİZDEN ALDIĞINIZ ürünler",
		"bizden yaptığın alışveriş",
		"bizden sipariş ettiğiniz ürünler",
		"bizden satın aldığınız her ürün",
		"bizden verdiğiniz siparişler",
		"bizden yaptığınız son alışveriş",
	} {
		unwarned(t, text, noPromise)
	}
	for _, form := range []string{
		"kargo bizden, aldığınız ürün sizden",
		"kahveler bizden",
		"kargo bizden! Yaptığınız alışverişe bakın",
		"bizden size küçük bir şey",
		"bizden alın",
		"kargo bizden: aldığınız her üründe",
	} {
		warnedOf(t, form, "bizden")
	}
}

func warnedOf(t *testing.T, text, word string) {
	t.Helper()
	for _, field := range fields {
		got := content.Warnings(with(field, text), both, noPromise, segment.Everyone())
		want := []content.Problem{{Field: field, Code: "promise", Found: word}}
		if !slices.Equal(got, want) {
			t.Errorf("%s %q: %+v, want %+v", field, text, got, want)
		}
	}
}
