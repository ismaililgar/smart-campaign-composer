package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"sync/atomic"
	"testing"

	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
)

type approvalShown struct {
	Selected  channelNumbers `json:"selected"`
	Reachable channelNumbers `json:"reachable"`
	Everyone  bool           `json:"everyone"`
	List      string         `json:"list"`
	TooLong   map[string]int `json:"too_long"`
	Repeats   []struct {
		ID         int64  `json:"id"`
		ApprovedAt string `json:"approved_at"`
		SameBrief  bool   `json:"same_brief"`
		SameRule   bool   `json:"same_rule"`
	} `json:"repeats"`
}

type channelNumbers struct {
	SMS   int `json:"sms"`
	Email int `json:"email"`
	Total int `json:"total"`
}

// ready posts the brief and waits for its content.
func (s site) ready(t *testing.T, brief string) (id int64, version int) {
	t.Helper()
	id = s.post(t, brief)
	return id, s.content(t, id, "ready").Version
}

func (s site) approval(t *testing.T, id int64) approvalShown {
	t.Helper()
	var p approvalShown
	s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d/approval", id), "", 200, &p)
	return p
}

// fixedTexts writes the same good texts every time.
func fixedTexts(sms string) httpapi.LLM {
	var asked atomic.Int32
	return writer(&asked, textAnswer(textsOf(sms, "konu", "metin")))
}

// textAnswer is a content call that always says answer.
func textAnswer(answer string) func(context.Context, int, llm.Request) (string, error) {
	return func(context.Context, int, llm.Request) (string, error) { return answer, nil }
}

// Row 34: the endpoint.
func TestWhatIsAboutToBeApprovedIsShown(t *testing.T) {
	long := strings.Repeat("a", 155) + " {{first_name}}" // 159 characters for Ada, 160 for Cana
	s := newSite(t, fixedTexts(long+" {{city}}"))
	s.exec(t, `INSERT INTO people VALUES
		(1, 'Ada', 'Er', 'Van', 'a@x.example', '+900000000001', true, true, '2025-01-01'),
		(2, 'Can', 'Er', 'Van', 'b@x.example', '+900000000002', true, false, '2025-01-01'),
		(3, 'Ece', 'Er', 'Van', 'c@x.example', '+900000000003', false, false, '2025-01-01')`)
	id, _ := s.ready(t, "Herkese indirim gönder")

	body := s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d/approval", id), "", 200, nil)
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &keys); err != nil || len(keys) != 7 {
		t.Errorf("%s: want the seven keys", body)
	}
	if string(keys["repeats"]) != "[]" {
		t.Errorf("repeats %s, want []", keys["repeats"])
	}
	p := s.approval(t, id)
	if p.Selected != (channelNumbers{2, 1, 2}) || p.Reachable != (channelNumbers{2, 1, 2}) || !p.Everyone ||
		p.List == "" || !maps.Equal(p.TooLong, map[string]int{"sms": 2}) {
		t.Errorf("got %s", body)
	}

	// Another campaign of the same brief is approved.
	other, _ := s.ready(t, "Herkese indirim gönder")
	s.exec(t, "UPDATE campaigns SET approved_at = '2026-03-01T10:00:00+03:00' WHERE id = $1", other)
	p = s.approval(t, id)
	if len(p.Repeats) != 1 || p.Repeats[0].ID != other || !p.Repeats[0].SameBrief || !p.Repeats[0].SameRule ||
		p.Repeats[0].ApprovedAt == "" {
		t.Errorf("repeats %+v", p.Repeats)
	}
	for _, unknown := range []string{"999", "abc"} {
		refusal(t, unknown, s.request("GET", "/api/campaigns/"+unknown+"/approval", "", nil), 404)
	}
}
