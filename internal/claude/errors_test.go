package claude_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/claude"
	"campaign-composer/internal/llm"
)

func apiError(typ, code, message, id string) obj {
	e := obj{"type": typ, "message": message}
	if code != "" {
		e["details"] = obj{"error_code": code}
	}
	return obj{"type": "error", "error": e, "request_id": id}
}

// answerStatus answers as the API does when it refuses. The retry headers keep the retries short.
func answerStatus(w http.ResponseWriter, status int, id, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Request-Id", id)
	w.Header().Set("Retry-After-Ms", "1")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func client(url string) *claude.Client {
	return claude.New(claude.Config{Key: "test-key", BaseURL: url})
}

func closedPort() string {
	s := httptest.NewServer(http.NotFoundHandler())
	s.Close()
	return s.URL
}

func TestStatusGivesItsKind(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		status    int
		typ, code string
		kind      llm.ErrorKind
		requests  int // 0: not stated
	}{
		{400, "invalid_request_error", "", llm.Access, 1},
		{401, "authentication_error", "", llm.Access, 1},
		{402, "billing_error", "", llm.Access, 0},
		{403, "permission_error", "", llm.Access, 1},
		{404, "not_found_error", "", llm.Access, 1},
		{429, "rate_limit_error", "enforced_spend_limit_reached", llm.Access, 0},
		{429, "rate_limit_error", "", llm.Busy, 0},
		{429, "rate_limit_error", "another_code", llm.Busy, 0},
		{408, "timeout_error", "", llm.Busy, 0},
		{409, "conflict_error", "", llm.Busy, 0},
		{413, "request_too_large", "", llm.Broken, 0},
		{500, "api_error", "", llm.Busy, 0},
		{503, "api_error", "", llm.Busy, 0},
		{529, "overloaded_error", "", llm.Busy, 3},
	} {
		t.Run(fmt.Sprintf("%d %s %s", c.status, c.typ, c.code), func(t *testing.T) {
			t.Parallel()
			seen, url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
				answerStatus(w, c.status, "req_ordinaryAbc", string(marshal(apiError(c.typ, c.code, "no", "req_ordinaryAbc"))))
			})
			got, err := respond(t, client(url), ask())
			e := refused(t, got, err, c.kind)
			// What the log needs.
			for _, want := range []string{fmt.Sprint(c.status), c.typ, "req_ordinaryAbc"} {
				if !strings.Contains(e.Error(), want) {
					t.Errorf("error = %q, want it to hold %q", e.Error(), want)
				}
			}
			if c.requests > 0 && len(seen) != c.requests {
				t.Errorf("%d requests, want %d", len(seen), c.requests)
			}
		})
	}
}

func TestNoConnectionIsBusy(t *testing.T) {
	t.Parallel()
	got, err := respond(t, client(closedPort()), ask())
	refused(t, got, err, llm.Busy)
}

func TestErrorInABegunStreamIsBusyAndAskedOnce(t *testing.T) {
	t.Parallel()
	whole := message("tool_use", call(0, "call_1", "first", `{"a":1}`))
	for before, events := range map[string][]obj{
		"the start":                  {start()},
		"half a text":                message("end_turn", text(0, "half"))[:3],
		"a whole tool call":          whole[:len(whole)-2],
		"a whole text":               append([]obj{start()}, text(0, "whole text")...),
		"everything but the message": whole[:len(whole)-1],
	} {
		for _, typ := range []string{"overloaded_error", "api_error", "rate_limit_error"} {
			t.Run(typ+" after "+before, func(t *testing.T) {
				t.Parallel()
				seen, url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Request-Id", "req_ordinaryAbc")
					send(w, events...)
					send(w, apiError(typ, "", "no", "req_ordinaryAbc"))
				})
				got, err := respond(t, client(url), ask())
				e := refused(t, got, err, llm.Busy)
				for _, want := range []string{typ, "req_ordinaryAbc"} {
					if !strings.Contains(e.Error(), want) {
						t.Errorf("error = %q, want it to hold %q", e.Error(), want)
					}
				}
				if len(seen) != 1 {
					t.Errorf("%d requests, want 1", len(seen))
				}
			})
		}
	}
}

func TestOverloadedTwiceThenTheAnswer(t *testing.T) {
	t.Parallel()
	asked := make(chan struct{}, 10)
	seen, url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		asked <- struct{}{}
		if len(asked) <= 2 {
			answerStatus(w, 529, "req_ordinaryAbc", string(marshal(apiError("overloaded_error", "", "no", "req_ordinaryAbc"))))
			return
		}
		send(w, message("end_turn", text(0, "at last"))...)
	})
	got, err := respond(t, client(url), ask())
	if err != nil || got.Text != "at last" || len(seen) != 3 {
		t.Errorf("text %q, error %v, %d requests; want the answer after 3", got.Text, err, len(seen))
	}
}

func TestRetryAfterBeyondTheDeadlineEndsWithIt(t *testing.T) {
	t.Parallel()
	_, url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write(marshal(apiError("rate_limit_error", "", "key "+secretKey+" brief "+secretBrief, "req_ordinaryAbc")))
	})
	const wait = 300 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	c := claude.New(claude.Config{Key: secretKey, BaseURL: url})
	done := make(chan error, 1)
	var got llm.Response
	began := time.Now()
	go func() {
		var err error
		got, err = c.Respond(ctx, secretAsk())
		done <- err
	}()
	select {
	case err := <-done:
		if took := time.Since(began); took > wait+limit {
			t.Errorf("Respond returned %v after the deadline", took-wait)
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("error = %v, want %v", err, context.DeadlineExceeded)
		}
		noSecrets(t, refused(t, got, err, llm.Busy), err)
	case <-time.After(wait + 2*limit):
		t.Fatal("Respond did not end with the deadline")
	}
}
