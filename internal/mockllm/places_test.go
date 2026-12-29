package mockllm_test

import (
	"strings"
	"testing"

	"campaign-composer/internal/person"
	"campaign-composer/internal/segment"
)

// harmony is the vowel of the suffix -lı after name.
func harmony(name string) string {
	vowel := "i"
	for _, r := range strings.ToLower(name) {
		switch r {
		case 'a', 'ı':
			vowel = "ı"
		case 'e', 'i':
			vowel = "i"
		case 'o', 'u':
			vowel = "u"
		case 'ö', 'ü':
			vowel = "ü"
		}
	}
	return vowel
}

// Row 19: every province with the endings of a person from there.
func TestEveryProvinceWithEveryEnding(t *testing.T) {
	for _, name := range person.Provinces {
		l := "l" + harmony(name)
		lar := "lar"
		if harmony(name) == "i" || harmony(name) == "ü" {
			lar = "ler"
		}
		wantSet(t, name+l+lar+"a indirim gönder", city(name))
		wantSet(t, name+"'"+l+" müşterilere indirim gönder", city(name))
		wantSet(t, name+"'"+l+lar+"a indirim gönder", city(name))
		wantSet(t, name+"daki müşterilere indirim gönder", city(name))
	}
}

// Row 19: names in use.
func TestOtherNamesOfProvinces(t *testing.T) {
	for written, name := range map[string]string{
		"Antep'teki": "Gaziantep", "Urfa'daki": "Şanlıurfa", "Maraş'taki": "Kahramanmaraş",
		"Afyon'daki": "Afyonkarahisar", "İçel'deki": "Mersin",
	} {
		wantSet(t, written+" müşterilere indirim gönder", city(name))
	}
}

func notCity(names ...string) segment.Condition {
	return segment.Condition{Field: segment.City, Operator: segment.NotIn, Value: segment.Cities(names)}
}

// Row 20.
func TestExcludedCities(t *testing.T) {
	wantSet(t, "İstanbul dışındaki müşterilere indirim gönder", notCity("İstanbul"))
	wantSet(t, "İstanbul dışında yaşayan müşterilere indirim gönder", notCity("İstanbul"))
	wantSet(t, "Ankara ve İzmir hariç herkese indirim gönder", notCity("Ankara", "İzmir"))
	wantSet(t, "İstanbul dışındaki son 30 günde alışveriş yapan müşterilere indirim gönder",
		notCity("İstanbul"), days(segment.Purchased, segment.InLastDays, 30))
}
