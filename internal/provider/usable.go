package provider

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"campaign-composer/internal/visible"
)

// What no service that sends would take.

// The longest texts, in code points. They are those of the app: a stricter
// provider would refuse messages the marketer approved.
const (
	maxSMSText     = 160
	maxSubjectText = 80
	maxEmailText   = 2000
)

const maxEmailAddress = 254 // bytes

// phoneNumber is a number with its country code.
var phoneNumber = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

// emailAddress says whether a is something, one @ and a domain with a dot in it.
func emailAddress(a string) bool {
	local, domain, _ := strings.Cut(a, "@")
	return len(a) <= maxEmailAddress && local != "" &&
		!strings.Contains(domain, "@") && strings.Contains(strings.Trim(domain, "."), ".") &&
		!strings.ContainsFunc(a, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}

// refused says why the address or a text of a message of a known channel, with
// the fields of its channel, cannot be sent; nil if it can.
func refused(m Message) error {
	longest := maxSMSText
	switch m.Channel {
	case "sms":
		if !phoneNumber.MatchString(m.Address) {
			return errors.New("the address is not a phone number with its country code")
		}
	case "email":
		longest = maxEmailText
		if !emailAddress(m.Address) {
			return errors.New("the address is not an email address")
		}
		if !visible.Any(m.Subject) {
			return errors.New("the subject shows nothing")
		}
		if utf8.RuneCountInString(m.Subject) > maxSubjectText {
			return errors.New("the subject is too long")
		}
	}
	if !visible.Any(m.Body) {
		return errors.New("the body shows nothing")
	}
	if utf8.RuneCountInString(m.Body) > longest {
		return errors.New("the body is too long")
	}
	return nil
}
