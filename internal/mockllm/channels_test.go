package mockllm_test

import (
	"strings"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/segment"
)

// Rows 16 and 19: the channels a brief names.
func TestTheChannelsOfABrief(t *testing.T) {
	sms, email, both := content.Channels{SMS: true}, content.Channels{Email: true}, content.Channels{SMS: true, Email: true}
	istanbul := joined([]segment.Condition{city("İstanbul")})
	for written, want := range map[string]*content.Channels{
		"SMS gönder": &sms, "sadece SMS gönder": &sms, "e-posta at": &email, "mail at": &email,
		"e-posta gönder": &email, "SMS ve e-posta gönder": &both, "indirim gönder": nil,
	} {
		for _, brief := range variants("İstanbul'daki müşterilere " + written) {
			result, err := compose(brief)
			if err != nil || result.Kind != composer.Rule || conditionsOf(result.Rule) != istanbul {
				t.Errorf("%q: %q %s %v, want the rule of İstanbul", brief, result.Kind, conditionsOf(result.Rule), err)
				continue
			}
			got := result.Channels
			if (got == nil) != (want == nil) || got != nil && *got != *want {
				t.Errorf("%q: channels %+v, want %+v", brief, got, want)
			}
		}
	}
}

// Row 17: the words about the tone are given back as they stand.
func TestTheToneOfABrief(t *testing.T) {
	for brief, words := range map[string]string{
		"İstanbul'daki müşterilere indirim gönder. Samimi ama kısa olsun.": "Samimi ama kısa",
		"İstanbul'daki müşterilere resmi bir dille indirim gönder.":        "resmi",
		"İstanbul'daki müşterilere indirim gönder.":                        "",
	} {
		result, err := compose(brief)
		if err != nil || result.Kind != composer.Rule {
			t.Errorf("%q: %q %v, want a rule", brief, result.Kind, err)
			continue
		}
		if words == "" && result.Tone != "" ||
			words != "" && (!strings.Contains(result.Tone, words) || !wholeWords(brief, result.Tone)) {
			t.Errorf("%q: tone %q, want the words %q of the brief", brief, result.Tone, words)
		}
	}
}
