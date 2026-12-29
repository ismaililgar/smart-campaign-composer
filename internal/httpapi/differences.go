package httpapi

// This file says where the brief and the stored rule differ.

import (
	"fmt"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/db"
)

var differenceTexts = map[composer.DifferenceCode]string{
	composer.CityNotInRule:  "Brief'te geçen %s koşullarda yok.",
	composer.CityNotInBrief: "Koşullardaki %s brief'te geçmiyor.",
	composer.DaysNotInBrief: "Koşullardaki %s günlük süre brief'te geçmiyor.",
	composer.CityReversed:   "%s için brief ile koşullar ters olabilir: biri bu ili istiyor, öteki dışarıda bırakıyor.",
}

func differencesOf(c db.Campaign) []string {
	texts := []string{}
	for _, d := range composer.Differences(c.Brief, c.Rule, answersOf(c.Rounds)...) {
		texts = append(texts, fmt.Sprintf(differenceTexts[d.Code], d.Found))
	}
	return texts
}
