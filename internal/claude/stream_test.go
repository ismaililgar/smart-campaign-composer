package claude_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/claude"
	"campaign-composer/internal/llm"
)

// refused checks a call that must give nothing that could be used.
func refused(t *testing.T, got llm.Response, err error, kinds ...llm.ErrorKind) *llm.CallError {
	t.Helper()
	if len(got.Calls) != 0 || got.Text != "" {
		t.Errorf("a failed call gave calls %+v and text %q", got.Calls, got.Text)
	}
	var e *llm.CallError
	if !errors.As(err, &e) {
		t.Fatalf("error = %v, want a *llm.CallError", err)
	}
	if len(kinds) > 0 && !slices.Contains(kinds, e.Kind) {
		t.Errorf("Kind = %q, want one of %q", e.Kind, kinds)
	}
	return e
}

// wholeAnswers are a whole tool call and a whole text, each with what they give.
var wholeAnswers = map[string]struct {
	block []obj
	calls int
	text  string
}{
	"call": {call(0, "call_1", "first", `{"a":1}`), 1, ""},
	"text": {text(0, "whole text"), 0, "whole text"},
}

func TestOnlyToolUseAndEndTurnCount(t *testing.T) {
	t.Parallel()
	for _, reason := range []any{"end_turn", "max_tokens", "stop_sequence", "tool_use", "pause_turn", "refusal",
		"model_context_window_exceeded", "schema_enforcement_failed", "something_new", nil} {
		for what, a := range wholeAnswers {
			t.Run(fmt.Sprintf("%v with a whole %s", reason, what), func(t *testing.T) {
				t.Parallel()
				client, _ := streaming(t, "", message(reason, a.block))
				got, err := respond(t, client, ask())
				if reason == "tool_use" || reason == "end_turn" {
					if err != nil || len(got.Calls) != a.calls || got.Text != a.text {
						t.Fatalf("calls %+v, text %q, error %v; want %d calls and %q", got.Calls, got.Text, err, a.calls, a.text)
					}
					return
				}
				kind := llm.Broken
				if reason == "refusal" {
					kind = llm.Refused
				}
				if e := refused(t, got, err, kind); e.Usage != wholeUsage {
					t.Errorf("Usage = %+v, want %+v", e.Usage, wholeUsage)
				}
			})
		}
	}
}

func TestStreamThatEndsEarlyDoesNotCount(t *testing.T) {
	t.Parallel()
	for what, a := range wholeAnswers {
		reason := "end_turn"
		if a.calls > 0 {
			reason = "tool_use"
		}
		events := message(reason, a.block)
		for n := 1; n <= len(events); n++ {
			for _, broken := range []bool{false, true} {
				name := fmt.Sprintf("%s, %d of %d events %s, broken=%v", what, n, len(events), events[n-1]["type"], broken)
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					_, url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
						send(w, events[:n]...)
						if broken {
							panic(http.ErrAbortHandler)
						}
					})
					client := claude.New(claude.Config{Key: "test-key", BaseURL: url})
					got, err := respond(t, client, ask())
					if n == len(events) {
						if err != nil || len(got.Calls) != a.calls || got.Text != a.text {
							t.Fatalf("calls %+v, text %q, error %v; want the whole answer", got.Calls, got.Text, err)
						}
						return
					}
					// A broken connection may also count as "no connection": busy.
					kinds := []llm.ErrorKind{llm.Broken}
					if broken {
						kinds = append(kinds, llm.Busy)
					}
					u := refused(t, got, err, kinds...).Usage
					if u.Input != wholeUsage.Input || u.CacheRead != wholeUsage.CacheRead || u.CacheWrite != wholeUsage.CacheWrite {
						t.Errorf("Usage = %+v, want the input side of %+v", u, wholeUsage)
					}
				})
			}
		}
	}
}

func TestPiecesArriveInOrderWhileWritten(t *testing.T) {
	t.Parallel()
	events := message("end_turn", thinking(0), text(1, "Merhaba ", "İzmir, ", "bugün ", "indirim"))
	cut := slices.IndexFunc(events, func(e obj) bool {
		d, _ := e["delta"].(obj)
		return d["type"] == "text_delta"
	}) + 1
	heard := make(chan struct{})
	_, url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		send(w, events[:cut]...)
		select { // the rest is written only after the first piece was taken
		case <-heard:
		case <-time.After(limit):
			t.Error("the first piece did not arrive while the answer was being written")
		}
		send(w, events[cut:]...)
	})
	client := claude.New(claude.Config{Key: "test-key", BaseURL: url})
	var pieces []string
	r := ask()
	r.Piece = func(p string) {
		if pieces = append(pieces, p); len(pieces) == 1 {
			close(heard)
		}
	}
	got, err := respond(t, client, r)
	atReturn := slices.Clone(pieces)
	if err != nil {
		t.Fatalf("Respond: %v", err)
	}
	want := []string{"Merhaba ", "İzmir, ", "bugün ", "indirim"}
	if !slices.Equal(atReturn, want) {
		t.Errorf("pieces at the return = %q, want %q", atReturn, want)
	}
	if got.Text != strings.Join(want, "") {
		t.Errorf("Text = %q", got.Text)
	}
}

func TestEndOfContextEndsTheCall(t *testing.T) {
	t.Parallel()
	whole := message("end_turn", text(0, "half"))
	for name, c := range map[string]struct {
		events   []obj // sent before the server stands still
		how      string
		deadline bool
	}{
		"cancelled before any answer":          {nil, "outside", false},
		"cancelled in the middle":              {whole[:3], "outside", false},
		"cancelled from inside Piece":          {whole[:3], "piece", false},
		"deadline before any answer":           {nil, "", true},
		"deadline in the middle":               {whole[:3], "", true},
		"deadline with only the last one left": {whole[:len(whole)-1], "", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			arrived, gone := make(chan struct{}), make(chan struct{})
			release := make(chan struct{})
			_, url := serve(t, func(w http.ResponseWriter, r *http.Request) {
				send(w, c.events...)
				close(arrived)
				select {
				case <-r.Context().Done():
					close(gone)
				case <-release:
				}
			})
			t.Cleanup(func() { close(release) }) // runs before the server closes
			client := claude.New(claude.Config{Key: "test-key", BaseURL: url})

			ctx, cancel := context.WithCancel(context.Background())
			want := context.Canceled
			if c.deadline {
				ctx, cancel = context.WithTimeout(context.Background(), 300*time.Millisecond)
				want = context.DeadlineExceeded
			}
			defer cancel()
			r := ask()
			ended := make(chan time.Time, 1) // when the context was ended by us
			if c.how == "piece" {
				r.Piece = func(string) { ended <- time.Now(); cancel() }
			}
			type answer struct {
				got llm.Response
				err error
			}
			done := make(chan answer, 1)
			began := time.Now()
			go func() {
				got, err := client.Respond(ctx, r)
				done <- answer{got, err}
			}()
			if c.how == "outside" {
				select {
				case <-arrived:
				case <-done:
					t.Fatal("Respond returned before the request reached the server or was cancelled")
				case <-time.After(limit):
					t.Fatal("no request reached the server")
				}
				ended <- time.Now()
				cancel()
			}
			var a answer
			select {
			case a = <-done:
			case <-time.After(300*time.Millisecond + limit):
				cancel()
				t.Fatal("Respond did not return within 1 s of the end of the context")
			}
			from := began.Add(300 * time.Millisecond)
			if !c.deadline {
				select {
				case from = <-ended:
				default:
					t.Fatalf("Respond returned before the context was cancelled: error %v", a.err)
				}
			}
			if took := time.Since(from); took > limit {
				t.Errorf("Respond returned %v after the end of the context", took)
			}
			if !errors.Is(a.err, want) {
				t.Errorf("error = %v, want %v", a.err, want)
			}
			// The kind of a call that we cancelled is not stated; the end of the time is busy.
			if c.deadline {
				refused(t, a.got, a.err, llm.Busy)
			} else {
				refused(t, a.got, a.err)
			}
			select {
			case <-gone:
			case <-time.After(limit):
				t.Error("the server did not see the request end")
			}
		})
	}
}
