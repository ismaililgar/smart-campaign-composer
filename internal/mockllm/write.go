package mockllm

// This file writes the texts of a campaign: one fixed text per channel, with the
// discount, the code and the link of the brief.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"campaign-composer/internal/content"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/person"
)

var digits = regexp.MustCompile(`[0-9]+`)

// longestSMS is the length of an SMS for the person with the longest first name.
func longestSMS(template string) int {
	return utf8.RuneCountInString(template) - utf8.RuneCountInString("{{first_name}}") + person.MaxNameLength
}

func write(brief string, answers []clarification, channels []string) (llm.Response, error) {
	// Typed answers are words of the marketer; options are not.
	written := brief
	for _, a := range answers {
		if a.typed() {
			written += "\n;\n" + a.Answer
		}
	}
	s := newScan(written)
	link, code, _ := linkAndCode(s)
	offer := "Size özel kampanya"
	promised := "size özel kampanyamız sizi bekliyor."
	if found := discountWords.FindString(" " + strings.Join(s.left, " ") + " "); found != "" {
		offer = "%" + digits.FindString(found) + " indirim"
		promised = offer + " sizi bekliyor."
		offer += " sizi bekliyor"
	}

	texts := map[string]string{}
	if slices.Contains(channels, "sms") {
		sms := "Merhaba {{first_name}}, " + promised
		if code != "" {
			sms += " Kod: " + code
		}
		// A link that does not fit is only in the email.
		if link != "" && longestSMS(sms+" "+link) <= content.MaxSMS {
			sms += " " + link
		}
		texts["sms"] = sms
	}
	if slices.Contains(channels, "email") {
		body := "Merhaba {{first_name}} {{last_name}},\n\n" + promised
		if code != "" {
			body += "\nKod: " + code
		}
		if link != "" {
			body += "\n" + link
		}
		texts["subject"], texts["body"] = offer, body+"\n\nSevgiler"
	}
	raw, err := json.Marshal(texts)
	if err != nil {
		return llm.Response{}, fmt.Errorf("mock: %w", err)
	}
	return llm.Response{Text: string(raw)}, nil
}
