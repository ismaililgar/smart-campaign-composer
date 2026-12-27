package content_test

import (
	"testing"

	"campaign-composer/internal/content"
)

// Rows 4, 5 and S4: a hyphen or a half does not hide another percentage.
func TestAPercentageWithAHyphenOrAHalfIsRefused(t *testing.T) {
	for _, text := range []string{
		"yüzde-elli indirim", "yüzde - elli indirim", "yüzde\u2013elli indirim", "yüzde-50 indirim",
		"yüzde otuz buçuk indirim", "yüzde otuzbuçuk indirim", "%30 buçuk indirim",
	} {
		numberRefused(t, text, thirty)
	}
}

// Rows 4 and 5.
func TestAHalfOrAHyphenThatSaysThePercentageOfTheBriefIsAccepted(t *testing.T) {
	accepted(t, "yüzde otuz buçuk indirim", "%30,5 indirim")
	accepted(t, "%30,5 indirim", "yüzde otuz buçuk indirim")
	accepted(t, "yüzde-otuz indirim", thirty)
}

var codesAfterTheCodeWord = []struct{ text, word string }{
	{"Kodunuz “bahar”", "bahar"},
	{"Kodu “BAHAR”", "BAHAR"},
	{"Kodunuz: “bahar”", "bahar"},
	{"Kodu girin “bahar”", "bahar"},
}

// Row 6 and P8.
func TestAQuotedWordAfterTheCodeWordIsRefused(t *testing.T) {
	for _, c := range codesAfterTheCodeWord {
		for _, field := range fields {
			got := content.Check(with(field, c.text), both, "indirim gönder")
			want := content.Problem{Field: field, Code: "code", Found: c.word}
			if len(got) == 0 {
				t.Errorf("%s %q: accepted, want code", field, c.text)
			}
			for _, p := range got {
				if p != want {
					t.Errorf("%s %q: %+v, want %+v", field, c.text, p, want)
				}
			}
		}
	}
}

// Row 6.
func TestAQuotedWordAfterTheCodeWordThatTheBriefHasIsAccepted(t *testing.T) {
	for _, c := range codesAfterTheCodeWord {
		accepted(t, c.text, "Herkese "+c.word+" koduyla indirim gönder")
	}
}
