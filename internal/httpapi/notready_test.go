package httpapi_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
)

// Rows 32, 34 and 50: the four endpoints of a campaign without a ready segment.
func TestTheEndpointsOfACampaignWithoutASegmentRefuse(t *testing.T) {
	var asked atomic.Int32
	s := newSite(t, counting(&asked))
	for _, c := range []struct{ state, ends string }{
		{"preparing", "1"}, {"preparing", "-1"}, {"question", "1"}, {"unsupported", "1"},
		{"not_recognized", "1"}, {"failed", "1"},
	} {
		var id int64
		err := s.owner.QueryRow(context.Background(), `INSERT INTO campaigns (brief, state, attempt_ends_at)
			VALUES ('a brief', $1, now() + make_interval(hours => $2::int)) RETURNING id`, c.state, c.ends).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		before := s.row(t, id)
		for _, r := range []struct{ method, path, body string }{
			{"POST", "content", `{"version":1}`},
			{"PUT", "channels", `{"version":1,"sms":true,"email":false}`},
			{"GET", "approval", ""},
			{"POST", "approval", `{"version":1,"list":"x","repeats":[]}`},
		} {
			what := fmt.Sprintf("%s %s of a %s campaign (%s h)", r.method, r.path, c.state, c.ends)
			refusal(t, what, s.request(r.method, fmt.Sprintf("/api/campaigns/%d/%s", id, r.path), r.body, nil), 409)
			if s.row(t, id) != before {
				t.Errorf("%s: the campaign changed", what)
			}
		}
	}
	s.jobs.Stop()
	if n := s.messages(t); n != 0 || asked.Load() != 0 {
		t.Errorf("%d messages, the LLM asked %d times", n, asked.Load())
	}
}
