package content_test

import (
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/content"
	"campaign-composer/internal/segment"
)

// long repeats piece to exactly n characters, ending in end.
func long(piece, end string, n int) string {
	runes := []rune(strings.Repeat(piece, n))[:n-len([]rune(end))]
	return string(runes) + end
}

// inTime fails unless f returns within 2 seconds.
func inTime(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	start := time.Now()
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("%s is not done after %v", what, time.Since(start))
	}
}

// Row 8 and P8: a brief or an answer of one long word keeps nobody waiting.
// 2,000 characters is the longest brief, content.MaxTemplate the longest text.
func TestATextOfOneLongWordIsCheckedInTime(t *testing.T) {
	for _, c := range []struct{ name, piece, end string }{
		{"on", "on", ""},
		{"yüzbin", "yüzbin", ""},
		{"elli and a letter", "elli", "x"},
		{"digits", "1234567890", ""},
		{"braces", "{", ""},
		{"dots", "a.", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			brief, text := long(c.piece, c.end, 2000), long(c.piece, c.end, content.MaxTemplate)
			texts := content.Texts{SMS: text, Subject: text, Body: text}
			inTime(t, "Check", func() { content.Check(texts, both, brief) })
			inTime(t, "Warnings", func() { content.Warnings(texts, both, brief, segment.Everyone()) })
		})
	}
}
