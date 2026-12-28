package content_test

import (
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/segment"
)

// 23: the warnings are computed at every read, also of a brief and texts of the
// greatest length that are all numbers.
func TestATextOfManyNumbersIsCheckedInTime(t *testing.T) {
	for _, c := range []struct{ name, brief, text string }{
		{"one long number", "altı ", "6 "},
		{"many words", "altı, ", "6 "},
		{"many words with a next word", "yüz al ", "100 al "},
		{"after amounts", "1 TL altı ", "6 "},
	} {
		t.Run(c.name, func(t *testing.T) {
			brief, text := long(c.brief, "", 2000), long(c.text, "", content.MaxTemplate)
			texts := content.Texts{SMS: text, Subject: text, Body: text}
			inTime(t, "Check", func() { content.Check(texts, both, brief) })
			inTime(t, "Warnings", func() { content.Warnings(texts, both, brief, segment.Everyone()) })
		})
	}
}
