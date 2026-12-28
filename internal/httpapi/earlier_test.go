package httpapi_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"campaign-composer/internal/llm"
)

// Rows 31 and 41, over HTTP: the earlier text is approved after "produce again"
// failed or was cut off.
func TestTheEarlierTextIsApprovedOverHTTP(t *testing.T) {
	for _, how := range []string{"failed", "interrupted"} {
		t.Run(how, func(t *testing.T) {
			var asked atomic.Int32
			entered, release := make(chan struct{}, 1), make(chan struct{})
			s := newSite(t, writer(&asked, func(ctx context.Context, n int, _ llm.Request) (string, error) {
				if n == 1 {
					return textsOf("ilk sms {{first_name}}", "ilk konu", "ilk metin"), nil
				}
				if how == "failed" {
					return "", errors.New("no answer")
				}
				entered <- struct{}{}
				select {
				case <-release:
				case <-ctx.Done():
				}
				return textsOf("geç sms", "geç konu", "geç metin"), nil
			}))
			s.exec(t, `INSERT INTO people VALUES
				(1, 'Ada', 'Er', 'Van', 'a@x.example', '+900000000001', true, true, '2025-01-01')`)
			id, version := s.ready(t, "Herkese indirim gönder")
			approval := fmt.Sprintf("/api/campaigns/%d/approval", id)
			list := s.approval(t, id).List

			s.produceAgain(t, id, version)
			if how == "interrupted" {
				<-entered
				s.exec(t, "UPDATE campaigns SET content_ends_at = now()") // instead of 70 s
			}
			c := s.content(t, id, how)
			if c.Content.SMS != "ilk sms {{first_name}}" || c.Version <= version {
				t.Fatalf("after the production: %+v, version %d", c.Content, c.Version)
			}
			refusal(t, "the version from before", s.request("POST", approval,
				fmt.Sprintf(`{"version":%d,"list":%q,"repeats":[]}`, version, list), nil), 409)
			if n := s.messages(t); n != 0 {
				t.Fatalf("%d messages", n)
			}
			s.send(t, "POST", approval,
				fmt.Sprintf(`{"version":%d,"list":%q,"repeats":[]}`, c.Version, s.approval(t, id).List), 200, nil)
			close(release) // a late answer of the model
			s.jobs.Stop()
			var sms, body string
			err := s.owner.QueryRow(context.Background(), `SELECT
				(SELECT body FROM messages WHERE channel = 'sms'), (SELECT body FROM messages WHERE channel = 'email')`).
				Scan(&sms, &body)
			if err != nil || s.messages(t) != 2 || sms != "ilk sms Ada" || body != "ilk metin" {
				t.Errorf("messages %q and %q, %v; want the earlier text", sms, body, err)
			}
		})
	}
}
