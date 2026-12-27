package content_test

import (
	"testing"

	"campaign-composer/internal/content"
)

// Row 6: a code is compared exactly as written.
func TestACodeInOtherCaseThanTheBriefIsRefused(t *testing.T) {
	for _, c := range []struct{ brief, text string }{
		{"bahar25", "BAHAR25"}, {"BAHAR25", "bahar25"}, {"BAHAR25", "Bahar25"}, {"Bahar25", "BAHAR25"},
		{"bahar", "BAHAR"}, {"BAHAR", "bahar"},
	} {
		brief := "Herkese " + c.brief + " koduyla indirim gönder"
		for _, text := range []string{"Kod: " + c.text, c.text + " koduyla alın"} {
			for _, field := range fields {
				got := content.Check(with(field, text), both, brief)
				if !has(got, field, "code") {
					t.Errorf("%s %q, brief with %q: %+v, want code", field, text, c.brief, got)
				}
			}
		}
	}
}
