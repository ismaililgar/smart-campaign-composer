package content_test

import (
	"strings"
	"testing"

	"campaign-composer/internal/content"
)

// A text of 4,000 letters may be stored, one of 4,001 is named, whatever the letters.
func TestTooLongNamesTheFirstTextAboveTheLimit(t *testing.T) {
	for _, letter := range []string{"a", "ş", "🎉"} {
		full, over := strings.Repeat(letter, 4000), strings.Repeat(letter, 4001)
		for want, texts := range map[string]content.Texts{
			"":        {SMS: full, Subject: full, Body: full},
			"sms":     {SMS: over, Subject: full, Body: over},
			"subject": {SMS: full, Subject: over, Body: over},
			"body":    {SMS: full, Subject: full, Body: over},
		} {
			if got := content.TooLong(texts); got != want {
				t.Errorf("%s: %q is too long, want %q", letter, got, want)
			}
		}
	}
}
