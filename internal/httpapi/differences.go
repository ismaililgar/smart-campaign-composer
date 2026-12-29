package httpapi

// This file says where the brief and the stored rule differ.

import (
	"strings"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/db"
)

var differenceTexts = map[composer.DifferenceCode]string{
	composer.CityNotInRule:  "Brief'te geçen %s koşullarda yok.",
	composer.CityNotInBrief: "Koşullardaki %s brief'te geçmiyor.",
	composer.DaysNotInBrief: "Koşullardaki %s günlük süre brief'te geçmiyor.",
	composer.CityReversed:   "%s için brief ile koşullar ters olabilir: biri bu ili istiyor, öteki dışarıda bırakıyor.",
	composer.PeriodShared: "Brief süreyi bir kez söylüyor; koşullar onu hem sepete ürün ekleme hem alışveriş yapmama için kullanıyor. " +
		"Bu sürede önce alışveriş yapıp sonra sepetine ürün ekleyenler mesajı almayabilir.",
	composer.AfterLastCart: "Koşullar son sepete eklemeden sonra alışveriş yapmayanları seçiyor; brief bunu söylemiyor. " +
		"Bu sürede önce alışveriş yapıp sonra sepetine ürün ekleyenler de mesajı alabilir.",
}

func differencesOf(c db.Campaign) []string {
	texts := []string{}
	for _, d := range composer.Differences(c.Brief, c.Rule, answersOf(c.Rounds)...) {
		texts = append(texts, strings.Replace(differenceTexts[d.Code], "%s", d.Found, 1))
	}
	return texts
}
