package content_test

import (
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/content"
	"campaign-composer/internal/segment"
)

func ruleOf(t *testing.T, conditions ...segment.Node) segment.Rule {
	t.Helper()
	rule, err := segment.New(segment.Group{Connective: segment.And, Children: conditions})
	if err != nil {
		t.Fatalf("rule: %v", err)
	}
	return rule
}

// warned returns the problems of field with code.
func warned(problems []content.Problem, field, code string) []content.Problem {
	var found []content.Problem
	for _, p := range problems {
		if p.Field == field && p.Code == code {
			found = append(found, p)
		}
	}
	return found
}

// Row 10.
func TestANumberThatOnlyDescribesTheAudienceIsWarnedAbout(t *testing.T) {
	day := func(m time.Month, d int) *calendar.Date { return &calendar.Date{Year: 2025, Month: m, Day: d} }
	dates := ruleOf(t, segment.Condition{Field: segment.Purchased, Operator: segment.InDates,
		Value: segment.DateRange{From: day(time.November, 1), To: day(time.November, 30)}})
	for name, c := range map[string]struct {
		brief, text, number string
		rule                segment.Rule
	}{
		"days": {"Son 45 günde alışveriş yapmayanlara indirim gönder", "45 gün geçerli", "45",
			ruleOf(t, segment.Condition{Field: segment.Purchased, Operator: segment.NotInLastDays, Value: segment.Number(45)})},
		"orders": {"En az 3 sipariş veren müşterilere indirim gönder", "3 sipariş sizi bekliyor", "3",
			ruleOf(t, segment.Condition{Field: segment.OrderCount, Operator: segment.AtLeast, Value: segment.Number(3)})},
		"lira": {"Toplam en az 5.000 TL harcayan müşterilere indirim gönder", "5.000 TL sizin", "5.000",
			ruleOf(t, segment.Condition{Field: segment.TotalSpent, Operator: segment.AtLeast, Value: segment.Number(500_000)})},
		"dates": {"1 Kasım 2025 ile 30 Kasım 2025 arasında alışveriş yapanlara indirim gönder",
			"30 Kasım'a kadar geçerli", "30", dates},
	} {
		texts := content.Texts{SMS: c.text, Subject: c.text, Body: c.text}
		if got := content.Check(texts, both, c.brief); len(got) != 0 {
			t.Errorf("%s: the text is refused: %+v", name, got)
		}
		got := content.Warnings(texts, both, c.brief, c.rule)
		for _, field := range fields {
			found := warned(got, field, "audience")
			if len(found) != 1 || !strings.Contains(found[0].Found, c.number) {
				t.Errorf("%s, %s: %+v, want one audience warning with %s", name, field, got, c.number)
			}
		}
		// A channel that is off has no text to warn about.
		for _, p := range content.Warnings(content.Texts{SMS: c.text}, smsOnly, c.brief, c.rule) {
			if p.Field != "sms" {
				t.Errorf("%s, sms only: %+v", name, p)
			}
		}
	}
}

// Row 10.
func TestANumberThatIsAlsoPromisedIsNotWarnedAbout(t *testing.T) {
	days := ruleOf(t, segment.Condition{Field: segment.Purchased, Operator: segment.NotInLastDays, Value: segment.Number(30)})
	spent := ruleOf(t, segment.Condition{Field: segment.TotalSpent, Operator: segment.AtLeast, Value: segment.Number(500_000)})
	for name, c := range map[string]struct {
		brief, text string
		rule        segment.Rule
	}{
		"30 percent beside 30 days": {"Son 30 günde alışveriş yapmayanlara %30 indirim gönder", "%30 indirim", days},
		"the same days twice":       {"Son 30 günde alışveriş yapmayanlara 30 gün geçerli indirim gönder", "30 gün geçerli", days},
		"the same amount twice":     {"Toplam en az 5.000 TL harcayanlara 5.000 TL çek gönder", "5.000 TL çek", spent},
		"no condition":              {"Herkese %30 indirim gönder", "%30 indirim", segment.Everyone()},
	} {
		texts := content.Texts{SMS: c.text, Subject: c.text, Body: c.text}
		for _, p := range content.Warnings(texts, both, c.brief, c.rule) {
			if p.Code == "audience" {
				t.Errorf("%s: %+v", name, p)
			}
		}
	}
}

var promises = []string{"ücretsiz", "bedava", "hediye", "armağan", "yarı fiyatına", "yarı yarıya"}

// Row 11.
func TestAPromiseThatTheBriefDoesNotMakeIsWarnedAbout(t *testing.T) {
	texts := []string{
		"Kargo ücretsiz", "Kargo bedava", "Size hediye var", "Size armağan var", "Her şey yarı fiyatına",
		"Yarı yarıya indirim", "KARGO ÜCRETSİZ", "KARGO BEDAVA", "SİZE HEDİYE VAR", "SİZE ARMAĞAN VAR",
		"HER ŞEY YARI FİYATINA", "YARI YARIYA İNDİRİM", "Kargo ücretsizdir", "Bedavaya getirin",
		"Hediyeniz hazır", "Armağanımız olsun",
	}
	for _, text := range texts {
		for _, field := range fields {
			got := content.Warnings(with(field, text), both, "Herkese indirim gönder", segment.Everyone())
			found := warned(got, field, "promise")
			if len(found) != 1 || found[0].Found == "" || !strings.Contains(text, found[0].Found) || len(got) != 1 {
				t.Errorf("%s %q: %+v, want one promise warning", field, text, got)
			}
		}
	}
}

// Row 11.
func TestAPromiseOfTheBriefAndTomorrowAreNotWarnedAbout(t *testing.T) {
	for _, promise := range promises {
		brief := "Herkese " + promise + " kampanyasını gönder"
		if got := content.Warnings(with("body", "Bu "+promise+" fırsat"), both, brief, segment.Everyone()); len(got) != 0 {
			t.Errorf("%q, also in the brief: %+v", promise, got)
		}
	}
	for _, text := range []string{"Yarın görüşürüz", "YARIN GÖRÜŞÜRÜZ", "Yarın fiyatlar değişiyor", plain} {
		if got := content.Warnings(with("sms", text), both, "Herkese indirim gönder", segment.Everyone()); len(got) != 0 {
			t.Errorf("%q: %+v", text, got)
		}
	}
}

// Row 12.
func TestALinkOrCodeOfTheBriefThatTheSMSLeavesOutIsWarnedAbout(t *testing.T) {
	for _, piece := range []string{"https://shop.com/indirim", "shop.com", "BAHAR25"} {
		brief := "Herkese " + piece + " ile indirim gönder"
		if piece == "BAHAR25" {
			brief = "Herkese BAHAR25 koduyla indirim gönder"
		}
		// The email has it; only the SMS counts.
		texts := content.Texts{SMS: plain, Subject: plain, Body: "Buyurun: " + piece + " sizi bekliyor"}
		got := content.Warnings(texts, both, brief, segment.Everyone())
		if len(got) != 1 || got[0].Field != "sms" || got[0].Code != "missing" || got[0].Found != piece {
			t.Errorf("%s left out: %+v, want one missing warning with it", piece, got)
		}
		texts.SMS = "Buyurun: " + piece + " sizi bekliyor"
		if got := content.Warnings(texts, both, brief, segment.Everyone()); len(got) != 0 {
			t.Errorf("%s in the SMS: %+v", piece, got)
		}
		texts.SMS = ""
		if got := content.Warnings(texts, emailOnly, brief, segment.Everyone()); len(got) != 0 {
			t.Errorf("%s without SMS: %+v", piece, got)
		}
	}
	const brief = "Herkese https://shop.com/indirim adresini gönder"
	if got := content.Warnings(with("sms", "Buyurun shop.com/indirim"), both, brief, segment.Everyone()); len(got) != 0 {
		t.Errorf("the link without its scheme: %+v", got)
	}
}
