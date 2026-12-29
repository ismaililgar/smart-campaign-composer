package httpapi_test

import (
	"encoding/json"
	"testing"
)

// Row 18: while no place is free, each door says what became of the wish and
// what to do. The texts are read by the marketer as they are.
func TestARefusalForWantOfAPlaceFitsWhatWasAsked(t *testing.T) {
	t.Parallel()
	const why = "Şu anda çok sayıda kampanya hazırlanıyor. "
	want := map[string]string{
		"brief":     why + "Brief'iniz kaydedilmedi ama burada duruyor; biraz sonra yeniden gönderin.",
		"answers":   why + "Cevaplarınız kaydedilmedi ama burada duruyor; biraz sonra yeniden gönderin.",
		"try again": why + "Bu kampanya için yeni bir deneme başlamadı; biraz sonra yeniden deneyin.",
		"new text":  why + "Yeni metin üretilmedi, kampanya olduğu gibi duruyor; biraz sonra yeniden deneyin.",
	}
	if len(want) != len(doors) {
		t.Fatalf("%d texts for %d doors", len(want), len(doors))
	}
	setup, s, g := prepared(t, nil)
	all := map[string]work{}
	for i, d := range doors {
		all[d.name] = d.make(t, setup, i)
	}
	s.fill(t, g, places)
	for name, w := range all {
		rec := s.do(w)
		var body struct{ Error string }
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 429 || body.Error != want[name] {
			t.Errorf("%s: %d %q, want 429 %q", name, rec.Code, body.Error, want[name])
		}
	}
}
