package provider_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/provider"
)

// Row 15, the control of TestTheHTTPClientOfGoDoesNotRepeatADroppedRequest: the
// count of recorded requests can see a repeat. With the header Idempotency-Key,
// Go's client sends a request whose reused connection drops once more by itself.
func TestTheCountOfRequestsSeesARepeatByTheHTTPClient(t *testing.T) {
	t.Parallel()
	pool := database(t)
	c := &chosen{}
	base := serving(t, pool, provider.Options{Choose: c.choose})

	for header, want := range map[string]int{"": 1, "Idempotency-Key": 2} {
		own := &http.Client{Transport: &http.Transport{}, Timeout: 10 * time.Second}
		key := "dropped " + header
		post := func(key string) error {
			request, err := http.NewRequest("POST", base+"/messages", strings.NewReader(text(sms(key))))
			if err != nil {
				t.Fatal(err)
			}
			if header != "" {
				request.Header.Set(header, key)
			}
			response, err := own.Do(request)
			if err == nil {
				// Read to the end, so that the connection is kept.
				_, _ = io.Copy(io.Discard, response.Body)
				response.Body.Close()
			}
			return err
		}
		c.next(provider.Normal)
		if err := post("first " + header); err != nil {
			t.Fatal(err)
		}
		c.next(provider.Dropped)
		if err := post(key); err == nil {
			t.Fatalf("header %q: the client saw no error", header)
		}
		var requests int
		err := pool.QueryRow(context.Background(), "SELECT count(*) FROM requests WHERE key = $1", key).Scan(&requests)
		if err != nil || requests != want {
			t.Errorf("header %q: %d requests arrived, want %d: %v", header, requests, want, err)
		}
	}
}
