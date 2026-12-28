package provider_test

import (
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/provider"
)

// Row 1. The decoder puts the replacement character where it cannot read the
// text, so two different texts would become one: two keys would be one message.
func TestTextThatCannotBeReadAsSentIsRefused(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{})
	start := time.Now()

	fields := []string{"key", "address", "subject", "body"}
	bad := map[string]string{
		"a byte ff":                  "\xff",
		"a byte fe":                  "\xfe",
		"a high half of a pair":      `\ud800`,
		"a low half of a pair":       `\udfff`,
		"the replacement character":  "\ufffd",
		"the replacement, as escape": `\ufffd`,
	}
	for _, field := range fields {
		for name, value := range bad {
			values := map[string]string{"key": "k", "address": "a", "subject": "s", "body": "b"}
			values[field] = "x" + value
			var parts []string
			for _, f := range fields {
				parts = append(parts, `"`+f+`":"`+values[f]+`"`)
			}
			body := `{"channel":"email",` + strings.Join(parts, ",") + `}`
			a, err := exchange("POST", base+"/messages", body)
			if err != nil || a.status != 400 {
				t.Errorf("%s in the %s: %d %v, want 400", name, field, a.status, err)
			}
		}
	}
	if got := records(t, pool); len(got) != 0 {
		t.Errorf("stored %q", got)
	}
	want := map[entry]int{
		{"email", "", "invalid", false}:  6,  // the key itself cannot be read
		{"email", "k", "invalid", false}: 18, // another field
	}
	got := entries(t, pool, start)
	for e, n := range want {
		if got[e] != n {
			t.Errorf("%+v recorded %d times, want %d", e, got[e], n)
		}
	}
	if len(got) != len(want) {
		t.Errorf("recorded: %v", got)
	}

	// A whole pair and the Turkish letters are text like any other.
	a, err := exchange("POST", base+"/messages", `{"key":"ş\ud83c\udf81","channel":"sms","address":"+905550000002","body":"İğ"}`)
	if err != nil || a.status != 200 {
		t.Errorf("a whole pair: %+v %v", a, err)
	}
}
