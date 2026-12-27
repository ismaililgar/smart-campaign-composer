package content_test

import (
	"strings"
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/segment"
)

// Row 2: a link written in an unusual way.
func TestAnAddressOrAFullWidthDotIsALink(t *testing.T) {
	for _, link := range []string{"192.168.10.20", "10.0.0.1", "http://10.0.0.1/kampanya", "shop\uff0ecom",
		"www\uff0eshop\uff0ecom"} {
		for _, field := range fields {
			got := content.Check(with(field, "Bakın: "+link+" sizi bekliyor"), both, "Herkese indirim gönder")
			if !has(got, field, "link") {
				t.Errorf("%s %q: %+v, want link", field, link, got)
			}
		}
	}
}

// Row 6: a code after "kodu" or "kodunuz" without a colon.
func TestAWordInCapitalsAfterKoduIsACode(t *testing.T) {
	for _, before := range []string{"kodu", "kodunuz", "İndirim kodu", "İndirim kodunuz"} {
		for _, code := range []string{"BAHAR", "ŞENLİK"} {
			for _, field := range fields {
				got := content.Check(with(field, before+" "+code), both, "Herkese indirim gönder")
				found := false
				for _, p := range got {
					found = found || p.Field == field && p.Code == "code" && strings.Contains(p.Found, code)
				}
				if !found {
					t.Errorf("%s %q: %+v, want code", field, before+" "+code, got)
				}
			}
		}
	}
}

// Row 10: days of a condition written as weeks or months.
func TestAConditionInWeeksOrMonthsIsWarnedAbout(t *testing.T) {
	for _, c := range []struct {
		brief, text string
		days        int
	}{
		{"Son 2 haftada alışveriş yapmayanlara indirim gönder", "2 hafta geçerli", 14},
		{"Son 2 ayda alışveriş yapmayanlara indirim gönder", "2 ay geçerli", 60},
	} {
		rule := ruleOf(t, segment.Condition{Field: segment.Purchased, Operator: segment.NotInLastDays,
			Value: segment.Number(c.days)})
		texts := content.Texts{SMS: c.text, Subject: c.text, Body: c.text}
		if got := content.Check(texts, both, c.brief); len(got) != 0 {
			t.Errorf("%q: the text is refused: %+v", c.text, got)
		}
		got := content.Warnings(texts, both, c.brief, rule)
		for _, field := range fields {
			found := warned(got, field, "audience")
			if len(found) != 1 || !strings.Contains(found[0].Found, "2") {
				t.Errorf("%q, %s: %+v, want one audience warning", c.text, field, got)
			}
		}
	}
}
