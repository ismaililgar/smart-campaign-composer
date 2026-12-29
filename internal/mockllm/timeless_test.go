package mockllm_test

import (
	"errors"
	"strings"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/llm"
)

// Rows 41 and 42 of the ticket: a condition written without a time.

// The conditions that exist only with a time, as a marketer writes them.
var timeless = []string{
	"sepetine ürün ekleyen",
	"sepetine ürün eklemeyen",
	"alışveriş yapan",
	"alışveriş yapmayan",
	"sipariş veren",
	"sipariş vermeyen",
	"sepetine ürün ekleyip alışveriş yapmayan",
	"sepetine ürün ekleyen ve alışveriş yapmayan",
	"sepetine ürün ekleyen ama alışveriş yapmayan",
}

// neverAllTime fails unless brief gives no rule: it is not recognized or it is
// asked about.
func neverAllTime(t *testing.T, brief string) {
	t.Helper()
	result, err := compose(brief)
	_, ok := result.Rule.Root()
	question := err == nil && result.Kind == composer.Question
	if ok || !(question || errors.Is(err, llm.ErrNotRecognized)) {
		t.Errorf("%q: %q %+v %v, want no rule", brief, result.Kind, result.Rule.Describe(), err)
	}
}

func TestAConditionWithoutATimeNeverMeansAllTime(t *testing.T) {
	for _, written := range timeless {
		neverAllTime(t, strings.ToUpper(written[:1])+written[1:]+" müşterilere indirim gönder")
		neverAllTime(t, "İstanbul'daki "+written+" müşterilere indirim gönder")
		neverAllTime(t, written+" ve Ankara'da yaşayan müşterilere indirim gönder")
	}
}

// Row 23: such a brief is asked about, and what comes of it has a time.
func TestAConditionWithoutATimeIsAsked(t *testing.T) {
	for _, written := range timeless {
		brief := "İstanbul'daki " + written + " müşterilere indirim gönder"
		for _, q := range asks(t, brief) {
			if q.Kind != composer.AskPeriod && q.Kind != composer.AskMeaning {
				t.Errorf("%q: %+v, want a question about the time", brief, q)
			}
		}
		finish(t, brief)
	}
}

func TestATimeBesideDoesNotGiveOneToAConditionWithout(t *testing.T) {
	for _, timed := range []string{
		"son 30 günde sepetine ürün ekleyen",
		"son 30 günde sepetine ürün eklemeyen",
		"son 15 günde alışveriş yapan",
		"son 90 günde en az 3 sipariş veren",
		"son 60 günde en az 500 TL harcayan",
	} {
		for _, written := range timeless {
			for _, between := range []string{" ve ", ", ", " ama "} {
				neverAllTime(t, timed+between+written+" müşterilere indirim gönder")
				neverAllTime(t, written+between+timed+" müşterilere indirim gönder")
			}
		}
	}
}

func TestATotalWithoutATimeSaysAllTime(t *testing.T) {
	totals := map[string]string{ // as written, as shown
		"en az 3 sipariş veren":               "Tüm zamanlarda sipariş sayısı: en az 3 adet",
		"en fazla 2 sipariş veren":            "Tüm zamanlarda sipariş sayısı: en fazla 2 adet",
		"tam 1 sipariş veren":                 "Tüm zamanlarda sipariş sayısı: tam 1 adet",
		"en az 500 TL harcayan":               "Tüm zamanlarda harcama: en az 500,00 TL",
		"en fazla 500 TL harcayan":            "Tüm zamanlarda harcama: en fazla 500,00 TL",
		"tam 500 TL harcayan":                 "Tüm zamanlarda harcama: tam 500,00 TL",
		"toplam en az 500 lira harcama yapan": "Tüm zamanlarda harcama: en az 500,00 TL",
	}
	for written, shown := range totals {
		for brief, others := range map[string]int{
			written + " müşterilere indirim gönder":                                       1,
			"İstanbul'daki " + written + " müşterilere indirim gönder":                    2,
			written + " ve son 30 günde sepetine ürün ekleyen müşterilere indirim gönder": 2,
			written + " ve son 15 günde alışveriş yapan müşterilere indirim gönder":       2,
		} {
			result, err := compose(brief)
			var texts []string
			for _, child := range result.Rule.Describe().Children {
				texts = append(texts, child.Text)
			}
			if err != nil || result.Kind != composer.Rule || len(texts) != others || !strings.Contains(strings.Join(texts, "; "), shown) {
				t.Errorf("%q: %q %q %v, want %q", brief, result.Kind, texts, err, shown)
			}
		}
	}
}
