package claude_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"testing"

	"campaign-composer/internal/claude"
	"campaign-composer/internal/llm"
)

const (
	secretKey   = "sk-ant-SECRETKEY-123abc"
	secretBrief = `GIZLIBRIEF: İzmir'de "sepet" bırakanlar`
)

func secretAsk() llm.Request {
	r := ask()
	r.Messages = []llm.Message{{Text: secretBrief}}
	return r
}

// noSecrets looks at every error of the chain, in every form it may be written.
func noSecrets(t *testing.T, e *llm.CallError, err error) {
	t.Helper()
	all := []string{string(e.Kind), e.Reason, fmt.Sprintf("%+v", e.Usage)}
	for rest := []error{err, e.Err}; len(rest) > 0; rest = rest[1:] {
		x := rest[0]
		if x == nil {
			continue
		}
		data, _ := json.Marshal(x)
		all = append(all, x.Error(), fmt.Sprintf("%v", x), fmt.Sprintf("%+v", x), fmt.Sprintf("%#v", x), string(data))
		switch u := x.(type) {
		case interface{ Unwrap() error }:
			rest = append(rest, u.Unwrap())
		case interface{ Unwrap() []error }:
			rest = append(rest, u.Unwrap()...)
		}
	}
	for _, s := range all {
		if strings.Contains(s, "SECRET") || strings.Contains(s, "GIZLIBRIEF") {
			t.Errorf("the error holds the key or the brief: %s", s)
			return
		}
	}
}

// failed requires an error before it says that the error holds no secret.
func failed(t *testing.T, key, url string) *llm.CallError {
	t.Helper()
	got, err := respond(t, claude.New(claude.Config{Key: key, BaseURL: url}), secretAsk())
	e := refused(t, got, err)
	noSecrets(t, e, err)
	return e
}

var quotes = map[string]string{
	"in a sentence": "the key " + secretKey + " may not ask: " + secretBrief,
	"the bare key":  secretKey,
	"the brief":     secretBrief,
}

func TestARefusalThatQuotesUsLeaksNothing(t *testing.T) {
	t.Parallel()
	for _, status := range []int{400, 401, 402, 403, 404, 408, 409, 413, 429, 500, 503, 529, 4290} {
		for what, q := range quotes {
			for _, format := range []string{"JSON", "no JSON"} {
				t.Run(fmt.Sprintf("%d, %s, %s", status, what, format), func(t *testing.T) {
					t.Parallel()
					status, code, id := status, q, q
					if status == 4290 { // the spend limit needs its own code
						status, code = 429, "enforced_spend_limit_reached"
					}
					body := string(marshal(apiError(q, code, q, id)))
					if format == "no JSON" {
						body = "<html>" + q
					}
					_, url := serve(t, func(w http.ResponseWriter, _ *http.Request) { answerStatus(w, status, id, body) })
					e := failed(t, secretKey, url)
					if !strings.Contains(e.Error(), fmt.Sprint(status)) {
						t.Errorf("error = %q, want the status %d", e.Error(), status)
					}
				})
			}
		}
	}
}

func TestAStreamThatQuotesUsLeaksNothing(t *testing.T) {
	t.Parallel()
	for what, q := range quotes {
		raw := func(s string) func(http.ResponseWriter) {
			return func(w http.ResponseWriter) { send(w, start()); _, _ = io.WriteString(w, s) }
		}
		for how, write := range map[string]func(http.ResponseWriter){
			"an error event": func(w http.ResponseWriter) { send(w, start(), apiError(q, q, q, q)) },
			"an ordinary type": func(w http.ResponseWriter) {
				send(w, start(), apiError("api_error", q, q, q))
			},
			"an error event that is no JSON": raw("event: error\ndata: {" + q + "\n\n"),
			"an event that is no JSON":       raw("event: content_block_start\ndata: {" + q + "\n\n"),
			"a body that is no stream":       func(w http.ResponseWriter) { _, _ = io.WriteString(w, q) },
			"a stop reason":                  func(w http.ResponseWriter) { send(w, message(q, text(0, "x"))...) },
		} {
			t.Run(how+", "+what, func(t *testing.T) {
				t.Parallel()
				_, url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Request-Id", q)
					write(w)
				})
				failed(t, secretKey, url)
			})
		}
	}
}

func TestNoConnectionLeaksNothing(t *testing.T) {
	t.Parallel()
	failed(t, secretKey, closedPort())
}

func TestSpacesAroundTheKeyAreCut(t *testing.T) {
	t.Parallel()
	for _, key := range []string{secretKey + "\n", secretKey + "\r\n", "  " + secretKey + "  ", "\t" + secretKey, "\n" + secretKey} {
		t.Run(fmt.Sprintf("%q", key), func(t *testing.T) {
			t.Parallel()
			seen, url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
				answerStatus(w, 401, "req_ordinaryAbc", string(marshal(apiError("authentication_error", "", secretKey, "req_ordinaryAbc"))))
			})
			failed(t, key, url)
			if len(seen) != 1 {
				t.Fatalf("%d requests, want 1", len(seen))
			}
			if r := <-seen; r.key != secretKey && r.auth != "Bearer "+secretKey {
				t.Errorf("the request carries the key %q %q, want it trimmed", r.key, r.auth)
			}
		})
	}
}

func TestAKeyWithALineBreakInsideSendsNothing(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"sk-ant-SECRET\nSECRETTAIL", "sk-ant-SECRET\r\nSECRETTAIL", "sk-ant-SECRET\rSECRETTAIL"} {
		t.Run(fmt.Sprintf("%q", key), func(t *testing.T) {
			t.Parallel()
			seen, url := serve(t, func(w http.ResponseWriter, _ *http.Request) { send(w, message("end_turn", text(0, "x"))...) })
			failed(t, key, url)
			if len(seen) != 0 {
				t.Errorf("%d requests, want none", len(seen))
			}
		})
	}
}

// Not parallel: it takes the standard logger and stderr for itself.
func TestTheClientWritesNothing(t *testing.T) {
	quoted := string(marshal(apiError("api_error", "", quotes["in a sentence"], "req_ordinaryAbc")))
	status := func(code int) string {
		_, url := serve(t, func(w http.ResponseWriter, _ *http.Request) { answerStatus(w, code, "req_ordinaryAbc", quoted) })
		return url
	}
	_, stream := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		send(w, start(), apiError("api_error", "", quotes["in a sentence"], "req_ordinaryAbc"))
	})
	cases := []struct{ key, url string }{
		{secretKey, status(401)}, {secretKey, status(529)}, {secretKey, stream}, {secretKey, closedPort()},
		{"sk-ant-SECRET\nSECRETTAIL", status(401)},
	}

	stderr, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	var logged strings.Builder
	oldStderr, oldLog := os.Stderr, log.Writer()
	os.Stderr = stderr
	log.SetOutput(&logged)
	defer func() { os.Stderr = oldStderr; log.SetOutput(oldLog); _ = stderr.Close() }()

	for _, c := range cases {
		got, err := respond(t, claude.New(claude.Config{Key: c.key, BaseURL: c.url}), secretAsk())
		var e *llm.CallError
		if !errors.As(err, &e) || got.Text != "" {
			t.Errorf("error = %v, text %q; want a *llm.CallError", err, got.Text)
		}
	}
	written, err := os.ReadFile(stderr.Name())
	if err != nil || len(written) > 0 || logged.Len() > 0 {
		t.Errorf("stderr %q, log %q, %v; want nothing", written, logged.String(), err)
	}
}

// The brief goes to the API alone, wherever the API may point.
func TestARedirectIsNotFollowed(t *testing.T) {
	t.Parallel()
	for _, status := range []int{301, 302, 303, 307, 308} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			t.Parallel()
			other, target := serve(t, func(w http.ResponseWriter, _ *http.Request) { send(w, message("end_turn", text(0, "x"))...) })
			target = strings.Replace(target, "127.0.0.1", "localhost", 1)
			_, url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Location", target+"/v1/messages")
				w.WriteHeader(status)
			})
			failed(t, secretKey, url)
			if len(other) != 0 {
				t.Errorf("%d requests reached the other host", len(other))
			}
		})
	}
}
