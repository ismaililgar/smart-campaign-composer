package content_test

import (
	"slices"
	"testing"
)

// Row 62: a percentage or an amount in the brief allows "indirim" and no other
// promise.
func TestAPercentageAllowsNoOtherPromiseThanADiscount(t *testing.T) {
	forms := slices.Clone(oldPromises)
	for _, entry := range slices.Concat(groupA, groupB) {
		if entry[0] != "indirim" {
			forms = append(forms, entry...)
		}
	}
	for _, brief := range []string{"Herkese %20 indirim gönder", "Herkese 50 TL indirim gönder",
		"Herkese yüzde kırk gönder"} {
		for _, form := range forms {
			promised(t, form, brief)
		}
	}
}
