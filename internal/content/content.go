// Package content says what a text of a campaign may hold.
package content

// Channels says which channels of a campaign are on.
type Channels struct{ SMS, Email bool }

// Texts are templates; a channel that is off has none.
type Texts struct{ SMS, Subject, Body string }

// Problem is something wrong with, or to warn about in, one field.
type Problem struct {
	Field, Code, Found string // Field: sms, subject, body or "" for the whole answer
	Word               string // the word of the brief that a "word" warning is about
}

// Limits in characters.
const (
	MaxSMS      = 160
	MaxSubject  = 80
	MaxBody     = 2000
	MaxTemplate = 4000
)
