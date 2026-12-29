package composer

// This file reads an answer to the content call while it is written. What it
// reads is only shown: the texts of a campaign come from the whole answer alone.

import (
	"bytes"
	"encoding/json"
	"strconv"
	"unicode/utf8"

	"campaign-composer/internal/content"
)

// maxAnswer ends an answer whose texts are short but that goes on beside them. The
// three longest texts that may be stored need up to 48 KB.
const maxAnswer = 64 << 10 // bytes

// reader reads the pieces of one answer.
type reader struct {
	on   content.Channels
	show func(content.Texts) // nil if nobody looks
	stop func()              // ends the call

	answer  []byte
	problem *content.Problem // why the answer was stopped
}

// piece shows the texts as far as they are written. It stops the answer once it
// can no longer be stored, so that nothing more is written, paid for and sent.
func (r *reader) piece(piece string) {
	if r.problem != nil {
		return
	}
	r.answer = append(r.answer, piece...)
	texts := partialTexts(r.answer, r.on)
	switch field := content.TooLong(texts); {
	case field != "":
		r.problem = &content.Problem{Field: field, Code: "size"}
	case len(r.answer) > maxAnswer:
		r.problem = &content.Problem{Code: "size"}
	}
	if r.problem != nil {
		r.stop()
		return
	}
	if r.show != nil {
		r.show(texts)
	}
}

// partialTexts reads the beginning of a flat JSON object of strings and returns
// the texts of the channels that are on. It stops at anything else, so nothing
// inside a nested value is ever shown. Of a repeated key the first one stays.
func partialTexts(answer []byte, on content.Channels) content.Texts {
	var t content.Texts
	into := map[string]*string{}
	if on.SMS {
		into["sms"] = &t.SMS
	}
	if on.Email {
		into["subject"], into["body"] = &t.Subject, &t.Body
	}
	rest := answer
	// next passes over c and the space around it.
	next := func(c byte) bool {
		rest = bytes.TrimLeft(rest, " \t\r\n")
		if len(rest) == 0 || rest[0] != c {
			return false
		}
		rest = bytes.TrimLeft(rest[1:], " \t\r\n")
		return true
	}
	seen := map[string]bool{}
	for more := next('{'); more; more = next(',') {
		key, after, closed := partialString(rest)
		rest = after
		if !closed || !next(':') {
			break
		}
		value, after, closed := partialString(rest)
		rest = after
		if field := into[key]; field != nil && !seen[key] {
			*field = value
		}
		seen[key] = true
		if !closed {
			break
		}
	}
	return t
}

// partialString reads the JSON string at the start of s. text is what has wholly
// arrived of it: no half of a character, an escape or a surrogate pair. closed
// says that the string ends, and rest is then what follows it.
func partialString(s []byte) (text string, rest []byte, closed bool) {
	if len(s) == 0 || s[0] != '"' {
		return "", nil, false
	}
	i := 1
	for i < len(s) && !closed {
		if s[i] == '"' {
			closed = true
			break
		}
		n := characterLength(s[i:])
		if n == 0 {
			break
		}
		i += n
	}
	// The standard decoder unescapes, so that the text is that of the result.
	if json.Unmarshal(append(append([]byte{}, s[:i]...), '"'), &text) != nil {
		return "", nil, false
	}
	if closed {
		rest = s[i+1:]
	}
	return text, rest, closed
}

// characterLength is the length of the character or escape at the start of s,
// inside a JSON string, or 0 if it has not wholly arrived or is no JSON.
func characterLength(s []byte) int {
	switch {
	case s[0] < 0x20:
		return 0
	case s[0] != '\\':
		if !utf8.FullRune(s) {
			return 0
		}
		_, n := utf8.DecodeRune(s)
		return n
	case len(s) < 2:
		return 0
	case s[1] != 'u':
		if bytes.IndexByte([]byte(`"\/bfnrt`), s[1]) < 0 {
			return 0
		}
		return 2
	case len(s) < 6:
		return 0
	}
	code, err := strconv.ParseUint(string(s[2:6]), 16, 32)
	if err != nil {
		return 0
	}
	// The first half of a pair waits for the escape that follows it.
	if after := s[6:]; code >= 0xd800 && code < 0xdc00 &&
		(len(after) == 0 || after[0] == '\\' && (len(after) == 1 || after[1] == 'u' && len(after) < 6)) {
		return 0
	}
	return 6
}
