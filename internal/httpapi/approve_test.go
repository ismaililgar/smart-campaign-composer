package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func (s site) messages(t *testing.T) (n int) {
	t.Helper()
	if err := s.owner.QueryRow(context.Background(), "SELECT count(*) FROM messages").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Row 50.
func TestTheApprovalEndpoint(t *testing.T) {
	s := newSite(t, fixedTexts("Merhaba {{first_name}}"))
	s.exec(t, `INSERT INTO people VALUES
		(1, 'Ada', 'Er', 'Van', 'a@x.example', '+900000000001', true, true, '2025-01-01'),
		(2, 'Can', 'Er', 'Van', 'b@x.example', '+900000000002', true, false, '2025-01-01')`)
	id, version := s.ready(t, "Herkese indirim gönder")
	p := s.approval(t, id)
	path := fmt.Sprintf("/api/campaigns/%d/approval", id)
	good := fmt.Sprintf(`{"version":%d,"list":%q,"repeats":[]}`, version, p.List)
	before := s.row(t, id)

	refused := func(method, path, body string, want int, headers map[string]string) {
		t.Helper()
		short := body
		if len(short) > 100 {
			short = short[:100]
		}
		refusal(t, path+" "+short, s.request(method, path, body, headers), want)
		if s.row(t, id) != before || s.messages(t) != 0 {
			t.Fatalf("%s %s: something was written", path, short)
		}
	}
	list := fmt.Sprintf("%q", p.List)
	for _, body := range []string{
		"", "{", "null", "[]", "{}", good + "{}", good + " x",
		`{"list":` + list + `,"repeats":[]}`,
		fmt.Sprintf(`{"version":%d,"repeats":[]}`, version),
		fmt.Sprintf(`{"version":%d,"list":%s}`, version, list),
		fmt.Sprintf(`{"version":0,"list":%s,"repeats":[]}`, list),
		fmt.Sprintf(`{"version":-1,"list":%s,"repeats":[]}`, list),
		fmt.Sprintf(`{"version":"%d","list":%s,"repeats":[]}`, version, list),
		fmt.Sprintf(`{"version":%d,"list":1,"repeats":[]}`, version),
		fmt.Sprintf(`{"version":%d,"list":%s,"repeats":["1"]}`, version, list),
		fmt.Sprintf(`{"version":%d,"list":%s,"repeats":[],"force":true}`, version, list),
	} {
		refused("POST", path, body, 400, nil)
	}
	refused("POST", path, good+strings.Repeat(" ", 16<<10+1-len(good)), 413, nil)
	refused("POST", "/api/campaigns/999/approval", good, 404, nil)
	refused("POST", "/api/campaigns/abc/approval", good, 404, nil)
	for _, headers := range []map[string]string{
		{"Sec-Fetch-Site": "cross-site"}, {"Sec-Fetch-Site": "same-site"}, {"Origin": "https://evil.example"},
	} {
		refused("POST", path, good, 403, headers)
	}
	// Refusals of the store.
	refused("POST", path, fmt.Sprintf(`{"version":%d,"list":%s,"repeats":[]}`, version-1, list), 409, nil)
	refused("POST", path, fmt.Sprintf(`{"version":%d,"list":"other","repeats":[]}`, version), 409, nil)

	rec := s.request("POST", path, good, nil)
	var receipt map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &receipt); rec.Code != 200 || err != nil || len(receipt) != 3 ||
		receipt["sms"] != 2.0 || receipt["email"] != 1.0 || receipt["approved_at"] == "" {
		t.Fatalf("approval: %d %s", rec.Code, rec.Body)
	}
	if n := s.messages(t); n != 3 {
		t.Errorf("%d messages, want 3", n)
	}
	// As after a lost answer.
	if again := s.request("POST", path, good, nil); again.Code != 200 || again.Body.String() != rec.Body.String() {
		t.Errorf("again: %d %s, want %s", again.Code, again.Body, rec.Body)
	}
	c := s.campaign(t, id)
	if c.Approved == nil || c.Approved.SMS != 2 || c.Approved.Email != 1 ||
		c.Approved.ApprovedAt.Format("2006-01-02T15:04") == "0001-01-01T00:00" {
		t.Errorf("approved %+v", c.Approved)
	}

	// An approved campaign takes no change.
	before = s.row(t, id)
	refusal(t, "content", s.again(id, c.Version), 409)
	refusal(t, "channels", s.request("PUT", fmt.Sprintf("/api/campaigns/%d/channels", id),
		fmt.Sprintf(`{"version":%d,"sms":true,"email":false}`, c.Version), nil), 409)
	refusal(t, "another version", s.request("POST", path,
		fmt.Sprintf(`{"version":%d,"list":%s,"repeats":[]}`, c.Version+1, list), nil), 409)
	if s.row(t, id) != before || s.messages(t) != 3 {
		t.Error("an approved campaign changed")
	}

	// A repeat is refused until it is named.
	other, v := s.ready(t, "Herkese indirim gönder")
	q := s.approval(t, other)
	path = fmt.Sprintf("/api/campaigns/%d/approval", other)
	refusal(t, "a repeat", s.request("POST", path,
		fmt.Sprintf(`{"version":%d,"list":%q,"repeats":[]}`, v, q.List), nil), 409)
	s.send(t, "POST", path, fmt.Sprintf(`{"version":%d,"list":%q,"repeats":[%d]}`, v, q.List, id), 200, nil)
	if n := s.messages(t); n != 6 {
		t.Errorf("%d messages, want 6", n)
	}
}
