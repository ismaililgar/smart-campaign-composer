package content_test

import (
	"strings"
	"testing"

	"campaign-composer/internal/content"
)

var quotedCodes = []struct{ text, word string }{
	{"“BAHAR” koduyla alın", "BAHAR"},
	{`"BAHAR" koduyla alın`, "BAHAR"},
	{"'BAHAR' kodunu girin", "BAHAR"},
	{"«BAHAR» kodu ile", "BAHAR"},
	{"“bahar” koduyla alın", "bahar"},
	{"Kodu girin: BAHAR", "BAHAR"},
}

// Row 6 and P8: quotes around a word do not hide that it is a code.
func TestACodeInQuotesThatIsNotInTheBriefIsRefused(t *testing.T) {
	for _, c := range quotedCodes {
		for _, field := range fields {
			got := content.Check(with(field, c.text), both, "indirim gönder")
			want := content.Problem{Field: field, Code: "code", Found: c.word}
			if len(got) == 0 {
				t.Errorf("%s %q: accepted, want code", field, c.text)
			}
			for _, p := range got {
				if p != want {
					t.Errorf("%s %q: %+v, want %+v", field, c.text, p, want)
				}
			}
		}
	}
}

// Row 6.
func TestAQuotedCodeOfTheBriefAndOrdinaryWordsAreAccepted(t *testing.T) {
	for _, c := range quotedCodes {
		for _, quoted := range []string{"%s", "“%s”", `"%s"`, "'%s'", "«%s»"} {
			accepted(t, c.text, "Herkese "+strings.Replace(quoted, "%s", c.word, 1)+" koduyla indirim gönder")
		}
	}
	for _, text := range []string{"“indirim” kodunu girin", "hediye kodunuz", "Sepete girin: indirim sizi bekliyor"} {
		accepted(t, text, "indirim gönder")
	}
}
