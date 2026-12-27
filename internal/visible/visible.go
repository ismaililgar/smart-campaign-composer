// Package visible says whether a text shows anything: one rule for the brief of
// the marketer and for the texts of the LLM.
package visible

import (
	"strings"
	"unicode"
)

// Any reports whether s holds a character that shows something by itself.
func Any(s string) bool { return strings.IndexFunc(s, shows) >= 0 }

// shows reports whether r shows anything by itself. Spaces, control and format
// characters, marks without a letter and the ignorable code points do not, and
// neither does the blank braille pattern, a symbol to Unicode.
func shows(r rune) bool {
	return !unicode.IsSpace(r) && r != '\u2800' &&
		!unicode.In(r, unicode.Cc, unicode.Cf, unicode.M, unicode.Other_Default_Ignorable_Code_Point)
}
