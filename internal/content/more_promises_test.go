package content_test

import (
	"slices"
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/segment"
)

// Each entry of the two lists as a text may write it: in small letters, in
// capitals and, where usual, with an ending.
var (
	groupA = [][]string{
		{"bizden", "BİZDEN", "bizdendir"},
		{"ikram", "İKRAM", "ikramımız"},
		{"cabası", "CABASI", "cabasıdır"},
		{"cabadan", "CABADAN"},
		{"masrafsız", "MASRAFSIZ", "masrafsızdır"},
		{"karşılıksız", "KARŞILIKSIZ", "karşılıksızdır"},
		{"bedelsiz", "BEDELSİZ", "bedelsizdir"},
		{"beleş", "BELEŞ", "beleşe"},
		{"ücret yok", "ÜCRET YOK", "ücret yoktur"},
		{"ücreti yok", "ÜCRETİ YOK", "ücreti yoktur"},
		{"ücret alınmaz", "ÜCRET ALINMAZ", "ücret alınmıyor"},
		{"ücreti almıyoruz", "ÜCRETİ ALMIYORUZ", "ücreti almayız"},
	}
	groupB = [][]string{
		{"yarım fiyat", "YARIM FİYAT", "yarım fiyatına"},
		{"kupon", "KUPON", "kuponunuz"},
		{"indirim", "İNDİRİM", "indirimli"},
		{"iade", "İADE", "iadeli"},
		{"faiz", "FAİZ", "faizsiz"},
		{"vade fark", "VADE FARK", "vade farksız"},
		{"taksit", "TAKSİT", "taksitle"},
		{"peşinat", "PEŞİNAT", "peşinatsız"},
		{"çekiliş", "ÇEKİLİŞ", "çekilişte"},
		{"ekstra", "EKSTRA"},
		{"puan", "PUAN", "puanlayın"},
		{"bonus", "BONUS", "bonusunuz"},
		{"cayma", "CAYMA", "caymadan"},
		{"garanti", "GARANTİ", "garantili"},
	}
	oldPromises = []string{"ücretsiz", "bedava", "hediye", "armağan"}
)

// noPromise is a brief that gives nothing away.
const noPromise = "Herkese mutlu yıllar dile"

// promised fails unless form in field gets exactly one warning, a promise with
// form as found.
func promised(t *testing.T, form, brief string) {
	t.Helper()
	for _, field := range fields {
		texts := with(field, "Bakın: "+form+" var")
		got := content.Warnings(texts, both, brief, segment.Everyone())
		want := []content.Problem{{Field: field, Code: "promise", Found: form}}
		if !slices.Equal(got, want) {
			t.Errorf("%s %q, brief %q: %+v, want %+v", field, form, brief, got, want)
		}
		if refused := content.Check(texts, both, brief); len(refused) != 0 {
			t.Errorf("%s %q, brief %q: refused %+v", field, form, brief, refused)
		}
	}
}

// unwarned fails on any warning about text.
func unwarned(t *testing.T, text, brief string) {
	t.Helper()
	for _, field := range fields {
		if got := content.Warnings(with(field, text), both, brief, segment.Everyone()); len(got) != 0 {
			t.Errorf("%s %q, brief %q: %+v, want no warning", field, text, brief, got)
		}
	}
}

// Row 62.
func TestAWordThatGivesSomethingAwayIsWarnedAbout(t *testing.T) {
	for _, forms := range slices.Concat(groupA, groupB) {
		for _, form := range forms {
			promised(t, form, noPromise)
		}
	}
}

// Row 62.
func TestAWordOfTheBriefInAnotherCaseOrEndingIsNotWarnedAbout(t *testing.T) {
	for _, forms := range slices.Concat(groupA, groupB) {
		for i, form := range forms {
			unwarned(t, "Bakın: "+form+" var", "Herkese "+forms[(i+1)%len(forms)]+" haberi ver")
		}
	}
}

// Row 62.
func TestADiscountNeedsAPercentageOrAnAmountInTheBrief(t *testing.T) {
	for _, brief := range []string{"Herkese %40 gönder", "Herkese 40% gönder", "Herkese yüzde kırk gönder",
		"Herkese yüzde 40 gönder", "Herkese ₺50 çek gönder", "Herkese 50 TL çek gönder",
		"Herkese elli lira çek gönder"} {
		for _, form := range []string{"indirim", "İNDİRİM", "indirimli"} {
			unwarned(t, "Bakın: "+form+" var", brief)
		}
	}
}

// Row 62.
func TestAWordOfGroupAIsAllowedByAnotherThatGivesTheSame(t *testing.T) {
	allowing := slices.Clone(oldPromises)
	for _, forms := range groupA {
		allowing = append(allowing, forms[0])
	}
	for _, forms := range groupA {
		for _, other := range allowing {
			unwarned(t, "Bakın: "+forms[0]+" var", "Herkese "+other+" kargo gönder")
		}
	}
}

// Row 62.
func TestAWordOfGroupBOrAnOldPromiseIsNotAllowedByAnother(t *testing.T) {
	for _, brief := range []string{"Herkese bedelsiz kargo gönder", "Herkese hediye gönder"} {
		for _, forms := range groupB {
			promised(t, forms[0], brief)
		}
	}
	for _, word := range oldPromises {
		for _, forms := range groupA {
			promised(t, word, "Herkese "+forms[0]+" kargo gönder")
		}
		for _, other := range oldPromises {
			if other != word {
				promised(t, word, "Herkese "+other+" kargo gönder")
			}
		}
	}
}

// Row 62: a word of the list counts only at the beginning of a word.
func TestAListedWordInsideAnotherWordIsNotWarnedAbout(t *testing.T) {
	for _, forms := range slices.Concat(groupA, groupB) {
		unwarned(t, "Bakın: abc"+forms[0]+" var", noPromise)
	}
	for _, text := range []string{"Gemiye bindirim başladı", "Sizden haber bekliyoruz",
		"Ziyadesiyle memnunuz", "Değerli müşterimiz, mağazamıza bekleriz"} {
		unwarned(t, text, noPromise)
	}
}
