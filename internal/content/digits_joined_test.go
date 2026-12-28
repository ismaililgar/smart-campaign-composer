package content_test

import (
	"fmt"
	"strings"
	"testing"

	"campaign-composer/internal/content"
)

const thirty = "%30 indirim"

// numberRefused fails unless text is refused for a number in every field.
func numberRefused(t *testing.T, text, brief string) {
	t.Helper()
	for _, field := range fields {
		if got := content.Check(with(field, text), both, brief); !has(got, field, "number") {
			t.Errorf("%s %q, brief %q: %+v, want number", field, text, brief, got)
		}
	}
}

// Row 4 and S4: digits of other kinds are numbers too.
func TestANumberInOtherDigitsIsRefused(t *testing.T) {
	for _, text := range []string{
		"%９０ indirim", "％９０ indirim", "yüzde ９０ indirim", "９００ TL indirim", "%٩٠ indirim",
		"%⁹⁰ indirim", "%𝟿𝟶 indirim", "%① indirim", "%½ indirim", "%３０ ve %９０ indirim",
	} {
		numberRefused(t, text, thirty)
	}
}

// Rows 4 and 5.
func TestANumberInJoinedWordsIsRefused(t *testing.T) {
	for _, text := range []string{"yüzdeelli indirim", "yüzde kırkbeş indirim", "ellibin TL", "kırksekiz saat"} {
		numberRefused(t, text, thirty)
	}
}

// Row 5: every joined number to 999.
func TestAJoinedNumberCountsLikeDigits(t *testing.T) {
	for n := 2; n <= 999; n++ {
		joined := strings.ReplaceAll(spell(n), " ", "")
		for _, form := range []struct{ digits, words string }{
			{"%%%d indirim", "yüzde %s indirim"}, {"%d TL indirim", "%s TL indirim"},
		} {
			text := fmt.Sprintf(form.words, joined)
			same, other := fmt.Sprintf(form.digits, n), fmt.Sprintf(form.digits, n+1)
			if got := content.Check(with("sms", text), both, same); len(got) != 0 {
				t.Fatalf("%q, brief %q: %+v, want it accepted", text, same, got)
			}
			if got := content.Check(with("sms", text), both, other); !has(got, "sms", "number") {
				t.Fatalf("%q, brief %q: %+v, want number", text, other, got)
			}
		}
	}
}

// Rows 4 and 5.
func TestASuffixAfterAModifierApostropheAndAJoinedPercentAreAccepted(t *testing.T) {
	accepted(t, "%30\u02bca varan indirim", thirty)
	accepted(t, "yüzdeotuz indirim", thirty)
}

// Row 5.
func TestAWordThatBeginsLikeANumberIsNone(t *testing.T) {
	for _, word := range []string{"onay", "onlar", "altın", "binlerce", "birlikte", "yüzünden", "kırkım"} {
		accepted(t, word+" sizi bekliyor", thirty)
		accepted(t, word+" gün sizi bekliyor", thirty)
	}
}
