package mockllm_test

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/mockllm"
	"campaign-composer/internal/person"
)

var channelChoices = []content.Channels{{SMS: true, Email: true}, {SMS: true}, {Email: true}}

// written asks the mock for the texts of brief and fails unless they may be
// stored.
func written(t *testing.T, brief string, on content.Channels) content.Texts {
	t.Helper()
	texts, err := composer.Write(context.Background(), mockllm.New(), brief, on)
	if err != nil {
		t.Fatalf("content of %q for %+v: %v", brief, on, err)
	}
	if got := content.Check(texts, on, brief); len(got) != 0 {
		t.Errorf("%q for %+v: %+v in %+v", brief, on, got, texts)
	}
	if (texts.SMS != "") != on.SMS || (texts.Subject != "") != on.Email || (texts.Body != "") != on.Email {
		t.Errorf("%q for %+v: texts %+v", brief, on, texts)
	}
	return texts
}

// recognized fails unless the mock gives a segment for brief.
func recognized(t *testing.T, brief string) {
	t.Helper()
	result, err := compose(brief)
	if err != nil || result.Kind != composer.Rule {
		t.Fatalf("segment of %q: %q %v, want a rule", brief, result.Kind, err)
	}
}

// longest is the SMS as the person with the longest values gets it.
func longest(sms string) int {
	city := ""
	for _, name := range person.Provinces {
		if utf8.RuneCountInString(name) > utf8.RuneCountInString(city) {
			city = name
		}
	}
	return utf8.RuneCountInString(strings.NewReplacer("{{first_name}}", strings.Repeat("ş", 50),
		"{{last_name}}", strings.Repeat("ğ", 50), "{{city}}", city).Replace(sms))
}

// Row 17.
func TestTheMockWritesTheContentOfEveryExample(t *testing.T) {
	discounts := map[string]string{}
	percent := regexp.MustCompile(`(?:%|yüzde )([0-9]+)`)
	for _, example := range mockllm.Examples {
		if found := percent.FindStringSubmatch(example); found != nil {
			discounts[example] = found[1]
		}
	}
	discounts["Herkese %45 indirim gönder"] = "45"
	discounts["Van'da yaşayanlara yüzde 5 indirim gönder"] = "5"
	discounts["Herkese indirim gönder"] = ""
	for _, example := range mockllm.Examples {
		if discounts[example] == "" {
			t.Fatalf("an example without an expected discount: %q", example)
		}
	}
	for brief, discount := range discounts {
		for _, on := range channelChoices {
			texts := written(t, brief, on)
			if discount == "" {
				continue
			}
			if on.SMS && !strings.Contains(texts.SMS, discount) {
				t.Errorf("%q: SMS %q without %%%s", brief, texts.SMS, discount)
			}
			if on.Email && !strings.Contains(texts.Body, discount) {
				t.Errorf("%q: body %q without %%%s", brief, texts.Body, discount)
			}
		}
	}
}

// Row 18.
func TestTheSMSOfTheMockFitsTheLongestPerson(t *testing.T) {
	fits := func(brief string) {
		t.Helper()
		sms := written(t, brief, content.Channels{SMS: true}).SMS
		if n := longest(sms); n > content.MaxSMS {
			t.Errorf("%q: the SMS %q has %d characters with the longest values", brief, sms, n)
		}
	}
	for _, brief := range append([]string{"Herkese %100 indirim gönder"}, mockllm.Examples...) {
		fits(brief)
	}
	for length := 4; length <= 40; length++ {
		brief := "Herkese " + strings.Repeat("A", length-2) + "25 koduyla %100 indirim gönder"
		// A code longer than 12 characters need not be recognized; one that is
		// must fit.
		// It may be asked about instead.
		if result, _ := compose(brief); length > 12 && result.Kind != composer.Rule {
			noRule(t, brief)
			continue
		}
		recognized(t, brief)
		fits(brief)
		fits("Herkese " + strings.Repeat("A", length-2) + "25 koduyla %100 indirim gönder https://shop.com/indirim")
	}
}

var endings = []string{"com.tr", "net.tr", "org.tr", "com", "net", "org", "io", "co", "shop", "store", "app",
	"biz", "info", "tr"}

// Row 19.
func TestTheMockTakesOverTheLinksOfABrief(t *testing.T) {
	links := []string{"https://shop.com", "http://shop.com", "https://shop.com/indirim", "www.shop.com",
		"www.shop.com/Yaz", "https://Shop.com/INDIRIM-Iyi"}
	for _, ending := range endings {
		links = append(links, "magaza."+ending)
	}
	for _, link := range links {
		for _, brief := range []string{"Herkese %30 indirim gönder " + link, "Herkese %30 indirim gönder " + link + "."} {
			recognized(t, brief)
			texts := written(t, brief, content.Channels{SMS: true, Email: true})
			if !strings.Contains(texts.SMS, link) || !strings.Contains(texts.Body, link) {
				t.Errorf("%q: the link %q is not taken over: %+v", brief, link, texts)
			}
		}
	}
}

// Row 19.
func TestTheMockTakesOverTheCodesOfABrief(t *testing.T) {
	for _, code := range []string{"BAHAR25", "BAHAR", "bahar25", "Bahar25"} {
		for _, brief := range []string{
			"Herkese " + code + " koduyla %30 indirim gönder",
			"Herkese %30 indirim gönder, kod: " + code,
			"Herkese " + code + " koduyla %30 indirim gönder shop.com",
		} {
			recognized(t, brief)
			texts := written(t, brief, content.Channels{SMS: true, Email: true})
			if !strings.Contains(texts.SMS, code) || !strings.Contains(texts.Body, code) {
				t.Errorf("%q: the code %q is not taken over: %+v", brief, code, texts)
			}
		}
	}
}

// Row 19: a link or a code does not hide a condition nobody can count.
func TestALinkOrCodeDoesNotHideAnUnsupportedCondition(t *testing.T) {
	for _, piece := range []string{"https://shop.com", "shop.com", "BAHAR25 koduyla", "kod: BAHAR25"} {
		recognized(t, "Herkese indirim gönder "+piece)
		unsupported(t, "25 yaşından büyük müşterilere indirim gönder "+piece, "yaşından")
		unsupported(t, "Kadın müşterilere indirim gönder "+piece, "Kadın")
		// An unknown word may be asked about.
		noRule(t, "İzmir'de yaşayan evli müşterilere indirim gönder "+piece)
	}
}

// Row 20, and row 18 with links of every length.
func TestALinkTooLongForTheSMSIsOnlyInTheEmail(t *testing.T) {
	sawIn, sawOut := false, false
	for length := 1; length <= 200; length++ {
		link := "https://shop.com/" + strings.Repeat("a", length)
		brief := fmt.Sprintf("Herkese %%30 indirim gönder %s", link)
		recognized(t, brief)
		texts := written(t, brief, content.Channels{SMS: true, Email: true})
		in := strings.Contains(texts.SMS, link)
		sawIn, sawOut = sawIn || in, sawOut || !in
		if n := longest(texts.SMS); n > content.MaxSMS || !in && strings.Contains(texts.SMS, "shop.com") {
			t.Fatalf("link of %d characters: SMS %q, %d characters with the longest values", len(link), texts.SMS, n)
		}
		if !strings.Contains(texts.Body, link) {
			t.Fatalf("link of %d characters: body %q without it", len(link), texts.Body)
		}
	}
	if !sawIn || !sawOut {
		t.Errorf("a short link in the SMS: %v; a long one left out: %v", sawIn, sawOut)
	}
}
