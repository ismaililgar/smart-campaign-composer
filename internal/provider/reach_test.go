package provider_test

import (
	"net/http"
	"testing"

	"campaign-composer/internal/provider"
)

// Row 1. The older rules, tried with an address a service would take, so that
// nothing else refuses the message.
func TestTheRulesOfTheFormHoldForAUsableAddress(t *testing.T) {
	t.Parallel()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	n := 0
	refused := func(name, channel string, change func(*provider.Message)) {
		t.Helper()
		n++
		m := of(channel, "refused "+count(n), 1)[0]
		change(&m)
		if a := send(t, base, m); a.status != http.StatusBadRequest {
			t.Errorf("%s: %+v, want 400", name, a)
		}
	}
	refused("a subject for an SMS", "sms", func(m *provider.Message) { m.Subject = "s" })
	refused("an email without a subject", "email", func(m *provider.Message) { m.Subject = "" })
	refused("an SMS without a body", "sms", func(m *provider.Message) { m.Body = "" })
	refused("a zero byte in a subject", "email", func(m *provider.Message) { m.Subject = "a\x00" })
	refused("a zero byte in a body", "sms", func(m *provider.Message) { m.Body = "a\x00" })
	// Encoded as the replacement character, which the provider cannot tell from
	// what it could not read.
	refused("unreadable text in a body", "sms", func(m *provider.Message) { m.Body = "a\ufffd" })
	refused("unreadable text in a subject", "email", func(m *provider.Message) { m.Subject = "a\ufffd" })
	if got := records(t, pool); len(got) != 0 {
		t.Errorf("stored %q", got)
	}
}
