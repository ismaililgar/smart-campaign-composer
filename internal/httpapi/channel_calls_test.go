package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sync/atomic"
	"testing"

	"campaign-composer/internal/llm"
)

// Rows 13 and 26: the stored choice reaches the LLM.
func TestOnlyTheChannelsThatAreOnAreAskedFor(t *testing.T) {
	for _, c := range []struct {
		name             string
		sms, email       bool
		answer           string
		channels, keys   []string
		wantSMS, subject string
	}{
		{"SMS off", false, true, `{"subject":"yeni konu","body":"yeni metin"}`,
			[]string{"email"}, []string{"body", "subject"}, "", "yeni konu"},
		{"email off", true, false, `{"sms":"yeni sms"}`,
			[]string{"sms"}, []string{"sms"}, "yeni sms", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			var asked atomic.Int32
			requests := make(chan llm.Request, 10)
			s := newSite(t, writer(&asked, func(_ context.Context, n int, r llm.Request) (string, error) {
				if n == 1 {
					return numbered(n), nil
				}
				requests <- r
				return c.answer, nil
			}))
			id, version := s.ready(t, simpleBrief)

			var changed produced
			s.send(t, "PUT", fmt.Sprintf("/api/campaigns/%d/channels", id),
				fmt.Sprintf(`{"version":%d,"sms":%t,"email":%t}`, version, c.sms, c.email), 200, &changed)
			s.produceAgain(t, id, changed.Version)
			got := s.content(t, id, "ready", "failed")
			s.jobs.Stop()

			if n := asked.Load(); n != 2 {
				t.Fatalf("%d content calls, want 2: the first and one for the channel that is on", n)
			}
			r := <-requests
			var message struct{ Channels []string }
			var schema struct{ Properties map[string]any }
			if len(r.Messages) != 1 || json.Unmarshal([]byte(r.Messages[0].Text), &message) != nil ||
				json.Unmarshal(r.Output, &schema) != nil {
				t.Fatalf("request %+v", r)
			}
			keys := slices.Sorted(maps.Keys(schema.Properties))
			if !slices.Equal(message.Channels, c.channels) || !slices.Equal(keys, c.keys) {
				t.Errorf("channels %v, schema %v; want %v and %v", message.Channels, keys, c.channels, c.keys)
			}
			body := ""
			if c.email {
				body = "yeni metin"
			}
			if got.Content.State != "ready" || got.Content.SMS != c.wantSMS || got.Content.Subject != c.subject ||
				got.Content.Body != body {
				t.Errorf("content %+v", got.Content)
			}
		})
	}
}
