package composer_test

import (
	"errors"
	"strings"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
)

// Row 1: a key that comes again takes nothing back from the screen, and the
// answer is refused.
func TestARepeatedKeyDoesNotChangeWhatWasShown(t *testing.T) {
	views, result, err := streamed(t, content.Channels{SMS: true},
		whole(`{"sms":"ilk metin"`, `,"sms":"ikinci`, ` metin"}`))
	var invalid *composer.InvalidContent
	if !errors.As(err, &invalid) || result != (content.Texts{}) {
		t.Errorf("result %+v %v, want it refused", result, err)
	}
	if got := views[len(views)-1].SMS; got != "ilk metin" {
		t.Errorf("the last view has %q, want the first text", got)
	}
}

// Row 1: an answer without an end does not grow on the screen without an end.
func TestAVeryLongAnswerIsNotShownWhole(t *testing.T) {
	pieces := []string{`{"body":"`}
	for range 200 {
		pieces = append(pieces, strings.Repeat("a", 1000))
	}
	views, _, err := streamed(t, content.Channels{Email: true}, whole(append(pieces, `","subject":"k"}`)...))
	if err == nil {
		t.Error("200,000 letters were taken")
	}
	longest := 0
	for _, v := range views {
		longest = max(longest, len(v.Body))
	}
	if longest < 4000 || longest > 70_000 {
		t.Errorf("up to %d letters were shown, want at least those of a text that may be stored and at most 70,000", longest)
	}
}
