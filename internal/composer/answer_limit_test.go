package composer_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/llm"
)

// endless writes start and then letter for as long as it is let, up to 1,000
// times, and counts what it wrote. A client that is told to stop returns its error.
func endless(start, letter string, written *[]int, requests *[]llm.Request) llm.Client {
	return respondFunc(func(ctx context.Context, r llm.Request) (llm.Response, error) {
		*requests = append(*requests, r)
		n := 0
		defer func() { *written = append(*written, n) }()
		if r.Piece != nil {
			r.Piece(start)
		}
		for ; n < 1_000 && ctx.Err() == nil; n++ {
			if r.Piece != nil {
				r.Piece(letter)
			}
		}
		if ctx.Err() != nil {
			return llm.Response{}, ctx.Err()
		}
		return said(start + strings.Repeat(letter, n) + `"}`), nil
	})
}

// An answer is stopped as soon as one of its texts can no longer be stored, and
// is asked for once more like any other bad answer.
func TestAnAnswerIsStoppedAtTheLongestText(t *testing.T) {
	for field, on := range map[string]content.Channels{"sms": {SMS: true}, "subject": {Email: true}, "body": {Email: true}} {
		for _, letter := range []string{"a", "ş", "🎉"} {
			for _, live := range []bool{true, false} {
				var written []int
				var requests []llm.Request
				longest := 0
				show := func(v content.Texts) {
					for _, text := range []string{v.SMS, v.Subject, v.Body} {
						longest = max(longest, utf8.RuneCountInString(text))
					}
				}
				if !live {
					show, longest = nil, 4000
				}
				_, err := composer.Stream(context.Background(), endless(`{"`+field+`":"`+strings.Repeat(letter, 3900), letter, &written, &requests), contentBrief, show, on)
				var invalid *composer.InvalidContent
				if !errors.As(err, &invalid) || len(invalid.Problems) != 1 || invalid.Problems[0] != (content.Problem{Field: field, Code: "size"}) {
					t.Errorf("%s of %s: %v, want its size as the problem", field, letter, err)
				}
				if len(written) != 2 || written[0] != 101 || written[1] != 101 {
					t.Errorf("%s of %s: %v letters were written after the first 3,900, want 101 in each of two tries", field, letter, written)
				}
				if longest != 4000 {
					t.Errorf("%s of %s: up to %d letters were shown, want 4,000", field, letter, longest)
				}
			}
		}
	}
}

// What is written beside the texts has an end too.
func TestAnAnswerThatIsNoTextIsStopped(t *testing.T) {
	for name, start := range map[string]string{"an unknown key": `{"note":"`, "a list": `["`, "no JSON": `hello `} {
		var written []int
		var requests []llm.Request
		_, err := composer.Stream(context.Background(), endless(start, strings.Repeat("a", 100), &written, &requests), contentBrief,
			func(content.Texts) {}, content.Channels{SMS: true})
		var invalid *composer.InvalidContent
		if !errors.As(err, &invalid) {
			t.Errorf("%s: %v, want it refused", name, err)
		}
		if len(written) != 2 || max(written[0], written[1]) > 656 {
			t.Errorf("%s: %v pieces of 100 bytes were written, want at most 64 KB in each of two tries", name, written)
		}
	}
}

// The try after a stopped answer knows why, and its texts are taken.
func TestAGoodAnswerAfterAStoppedOneIsTaken(t *testing.T) {
	var written []int
	var requests []llm.Request
	long := endless(`{"sms":"`+strings.Repeat("a", 3900), "a", &written, &requests)
	client := respondFunc(func(ctx context.Context, r llm.Request) (llm.Response, error) {
		if len(requests) == 0 {
			return long.Respond(ctx, r)
		}
		requests = append(requests, r)
		if ctx.Err() != nil {
			t.Error("the second try starts stopped")
		}
		return said(`{"sms":"kısa"}`), nil
	})
	got, err := composer.Stream(context.Background(), client, contentBrief, func(content.Texts) {}, content.Channels{SMS: true})
	if err != nil || got != (content.Texts{SMS: "kısa"}) || len(requests) != 2 {
		t.Fatalf("%+v, %v after %d requests; want the second answer", got, err, len(requests))
	}
	messages := requests[1].Messages
	if last := messages[len(messages)-1].Text; !strings.Contains(last, "sms: size") {
		t.Errorf("the second request says %q, want the problem", last)
	}
	for _, m := range messages {
		if m.Assistant != nil {
			t.Error("a piece of an answer goes back as an answer")
		}
	}
}

// A text of exactly 4,000 letters in every field is no reason to stop, also with
// every letter written as an escape.
func TestTheLongestTextsAreNotStopped(t *testing.T) {
	on := content.Channels{SMS: true, Email: true}
	long := strings.Repeat("ş", 4000)
	plain, err := json.Marshal(map[string]string{"sms": long, "subject": long, "body": long})
	if err != nil {
		t.Fatal(err)
	}
	for name, answer := range map[string]string{"plain": string(plain), "in part as escapes": strings.Replace(string(plain), "ş", `\u015f`, 4000)} {
		var pieces []string
		for rest := answer; rest != ""; {
			n := min(100, len(rest))
			pieces, rest = append(pieces, rest[:n]), rest[n:]
		}
		_, got, err := streamed(t, on, whole(pieces...))
		if err != nil || got != (content.Texts{SMS: long, Subject: long, Body: long}) {
			t.Errorf("%s: %d letters, %v; want all", name, utf8.RuneCountInString(got.Body), err)
		}
	}
}

// The end of the caller is not taken for an answer that is too long.
func TestTheEndOfTheCallerIsNoBadAnswer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	client := respondFunc(func(ctx context.Context, r llm.Request) (llm.Response, error) {
		calls++
		r.Piece(`{"sms":"yarım`)
		cancel()
		return llm.Response{}, ctx.Err()
	})
	_, err := composer.Stream(ctx, client, contentBrief, func(content.Texts) {}, content.Channels{SMS: true})
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Errorf("%v after %d calls, want the end of the caller after one", err, calls)
	}
}

// Every request to the LLM says how much it may write.
func TestEveryRequestHasALimitOfTokens(t *testing.T) {
	check := func(what string, requests []llm.Request, want int) {
		t.Helper()
		if len(requests) != want {
			t.Errorf("%s: %d requests, want %d", what, len(requests), want)
		}
		for i, r := range requests {
			if r.MaxTokens != 8000 {
				t.Errorf("%s: request %d may take %d tokens, want 8,000", what, i+1, r.MaxTokens)
			}
		}
	}
	var requests []llm.Request
	client := respondFunc(func(_ context.Context, r llm.Request) (llm.Response, error) {
		requests = append(requests, r)
		return said("no JSON and no call"), nil
	})
	if _, err := composer.Compose(context.Background(), client, contentBrief, calendar.Date{Year: 2026, Month: 12, Day: 29}); err == nil {
		t.Error("a rule without a call")
	}
	check("the segment", requests, 5)
	requests = nil
	if _, err := composer.Write(context.Background(), client, contentBrief, content.Channels{SMS: true}); err == nil {
		t.Error("texts without JSON")
	}
	check("the texts", requests, 2)
}
