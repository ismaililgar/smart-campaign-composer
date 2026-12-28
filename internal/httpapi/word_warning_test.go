package httpapi_test

import (
	"slices"
	"testing"
)

// 23, row 8.
func TestTheWarningOfAWordNumberNamesTheNumberAndTheWord(t *testing.T) {
	s := newSite(t, fixedAnswer(textsOf("6 ürün sizi bekliyor", "konu", "metin")))
	id := s.post(t, "500 TL altı ürünleri duyur")
	got := s.content(t, id, "ready", "failed").Content
	want := []string{"SMS: 6 için brief'te yalnızca “altı” sözcüğü var; orada bir sayı olmayabilir."}
	if got.State != "ready" || !slices.Equal(got.Warnings, want) {
		t.Errorf("%+v, want %q", got, want)
	}
}
