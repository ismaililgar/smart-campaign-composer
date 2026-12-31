package mockllm

// This file writes the texts of a campaign: a fixed text per channel that follows
// the tone and the occasion, with the discount, the code and the link of the brief.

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

var (
	closeTone  = pattern(`(?:samimi|sicak|eglenceli|enerjik|icten|neseli|tatli)`)
	formalTone = pattern(`(?:resmi|nazik|ciddi|kibar|saygili)`)
	thanks     = pattern(`tesekkur\S*`)
	welcome    = pattern(`hos ?geldin(?:iz)?`)
	newYear    = pattern(`yeni yil`)
)

// manner is how to address people, near for "sen", and a sentence for the
// occasion if the brief of s names one.
func manner(s *scan) (near bool, occasion string) {
	folded := " " + strings.Join(s.left, " ") + " "
	all, _ := conditions(s)
	if set, _ := message(s); set.tone != nil {
		tone := " " + strings.Join(newScan(*set.tone).left, " ") + " "
		near = closeTone.MatchString(tone) && !formalTone.MatchString(tone)
	}
	pick := func(sen, siz string) string {
		if near {
			return sen
		}
		return siz
	}
	switch {
	case slices.ContainsFunc(all, func(c *condition) bool {
		return c.values["field"] == "cart_added" && c.values["operator"] == "in_last_days"
	}):
		occasion = pick("Sepetine eklediklerini unutma!", "Sepetinize eklediklerinizi unutmayın.")
	case thanks.MatchString(folded):
		occasion = pick("Bizi tercih ettiğin için teşekkür ederiz.", "Bizi tercih ettiğiniz için teşekkür ederiz.")
	case welcome.MatchString(folded):
		occasion = pick("Aramıza hoş geldin!", "Aramıza hoş geldiniz.")
	case newYear.MatchString(folded):
		occasion = pick("Yeni yılın kutlu olsun!", "Yeni yılınız kutlu olsun.")
	}
	return near, occasion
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
	discount := discountWords.FindString(" " + strings.Join(s.left, " ") + " ")
	near, occasion := manner(s)
	offer, promised := "Size özel kampanya", "size özel kampanyamız sizi bekliyor."
	if near {
		offer, promised = "Sana özel kampanya", "sana özel kampanyamız seni bekliyor."
	}
	if discount != "" {
		offer = "%" + digits.FindString(discount) + " indirim sizi bekliyor"
		if near {
			offer = strings.Replace(offer, "sizi", "seni", 1)
		}
		promised = offer + "."
	}
	full := promised
	if occasion != "" {
		full = occasion + " " + strings.ToUpper(promised[:1]) + promised[1:]
	}

	texts := map[string]string{}
	if slices.Contains(channels, "sms") {
		sms := func(message string) string {
			text := "Merhaba {{first_name}}, " + message
			if code != "" {
				text += " Kod: " + code
			}
			// A link that does not fit is only in the email.
			if link != "" && longestSMS(text+" "+link) <= content.MaxSMS {
				text += " " + link
			}
			return text
		}
		// The sentence for the occasion gives way to a code and a link.
		whole, short := sms(full), sms(promised)
		if longestSMS(whole) > content.MaxSMS || !strings.Contains(whole, link) && strings.Contains(short, link) {
			whole = short
		}
		texts["sms"] = whole
	}
	if slices.Contains(channels, "email") {
		body := "Merhaba {{first_name}} {{last_name}},\n\n" + full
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
