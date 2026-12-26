// Package person holds the rules a Person (Kişi) must satisfy. The database
// enforces the same rules as constraints.
package person

import (
	"errors"
	"slices"
	"unicode/utf8"
)

// MaxNameLength is the longest first or last name, in characters.
const MaxNameLength = 50

// Errors returned by Validate.
var (
	ErrFirstName = errors.New("invalid first name")
	ErrLastName  = errors.New("invalid last name")
	ErrCity      = errors.New("city is not one of the 81 provinces")
)

// Validate checks the fields of a Person that end up in message content.
func Validate(firstName, lastName, city string) error {
	switch {
	case !ValidName(firstName):
		return ErrFirstName
	case !ValidName(lastName):
		return ErrLastName
	case !slices.Contains(Provinces, city):
		return ErrCity
	}
	return nil
}

// ValidName reports whether s is an acceptable first or last name: 1 to 50
// characters, each a Latin letter, space, hyphen, apostrophe or period, at
// least one of them a letter.
func ValidName(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	if utf8.RuneCountInString(s) > MaxNameLength {
		return false
	}
	hasLetter := false
	for _, r := range s {
		switch {
		case isLetter(r):
			hasLetter = true
		case r != ' ' && r != '-' && r != '\'' && r != '.':
			return false
		}
	}
	return hasLetter
}

// isLetter lists letters as fixed code point ranges instead of using
// unicode.IsLetter: PostgreSQL's idea of a letter depends on its locale and
// would not match Go's.
func isLetter(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		return true
	// Latin-1 and Latin Extended-A letters, without × (U+00D7) and ÷ (U+00F7).
	case r >= 0x00C0 && r <= 0x017F:
		return r != 0x00D7 && r != 0x00F7
	}
	return false
}
