package httpapi_test

import (
	"bytes"
	"context"
	"log"
	"os"
	"strings"
	"sync"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/llm"
)

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// Row 9: a fault below may panic with what it was given. The log keeps where it
// was and of what type, and the words only of an error of Go itself.
func TestAPanicWritesNoRequestIntoTheLog(t *testing.T) {
	l := &lockedBuffer{}
	log.SetOutput(l)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	var empty []int
	for name, c := range map[string]struct {
		value func(r llm.Request) any // nil: an error of Go
		want  string
	}{
		"a text":         {func(r llm.Request) any { return "cannot send " + r.Messages[0].Text }, "of type string"},
		"an error":       {func(r llm.Request) any { return &llm.CallError{Reason: r.Messages[0].Text} }, "of type *llm.CallError"},
		"an error of Go": {nil, "index out of range"},
	} {
		for _, stage := range []string{"segment", "texts"} {
			t.Run(name+", "+stage, func(t *testing.T) {
				s := named(t, "m", func(ctx context.Context, r llm.Request) (llm.Response, error) {
					if stage == "texts" && r.Output == nil {
						return calls(composer.ProposeSegment, `{"everyone":true,"items":[]}`)(ctx, r)
					}
					if c.value == nil {
						_ = empty[len(r.Messages)]
					}
					panic(c.value(r))
				})
				id := s.post(t, "Herkese gizlisöz indirimi")
				if stage == "texts" {
					s.content(t, id, "failed")
				} else {
					s.settled(t, id)
				}
				s.jobs.Stop()
				written := l.String()
				if strings.Contains(written, "gizlisöz") {
					t.Error("the brief is in the log")
				}
				if !strings.Contains(written, c.want) || !strings.Contains(written, "panic_log_test.go") {
					t.Errorf("want %q and the place of the panic in the log", c.want)
				}
			})
		}
	}
}
