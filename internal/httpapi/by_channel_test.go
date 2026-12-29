package httpapi_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const threeMessages = `INSERT INTO people VALUES
	(1, 'Ada', 'Er', 'Van', 'a@x.example', '+900000000001', true, true, '2025-01-01'),
	(2, 'Can', 'Er', 'Van', 'b@x.example', '+900000000002', true, false, '2025-01-01')`

// approved is a campaign with two SMS and one email in the queue.
func (s site) approved(t *testing.T) int64 {
	t.Helper()
	s.exec(t, threeMessages)
	id, version := s.ready(t, "Herkese indirim gönder")
	body := fmt.Sprintf(`{"version":%d,"list":%q,"repeats":[]}`, version, s.approval(t, id).List)
	s.send(t, "POST", fmt.Sprintf("/api/campaigns/%d/approval", id), body, 200, nil)
	return id
}

// Rows 2 and 3, over HTTP.
func TestACampaignTellsItsNumbersByChannel(t *testing.T) {
	s := newSite(t, fixedTexts("Merhaba {{first_name}}"))
	id := s.approved(t)
	s.exec(t, "UPDATE messages SET state = 'sending'")
	s.exec(t, "UPDATE messages SET state = 'uncertain' WHERE channel = 'sms' AND person_id = 1")
	s.exec(t, "UPDATE messages SET state = 'failed' WHERE channel = 'email'")
	var got map[string]json.RawMessage
	s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", id), "", 200, &got)
	const want = `{"sms":{"queued":0,"sending":1,"sent":0,"failed":0,"skipped":0,"uncertain":1,"cancelled":0,"per_second":0},` +
		`"email":{"queued":0,"sending":0,"sent":0,"failed":1,"skipped":0,"uncertain":0,"cancelled":0,"per_second":0}}`
	if string(got["by_channel"]) != want {
		t.Errorf("by_channel %s, want %s", got["by_channel"], want)
	}
	other, _ := s.ready(t, "Herkese indirim gönder")
	if body := s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", other), "", 200, nil); strings.Contains(body, "by_channel") {
		t.Errorf("not approved: %s", body)
	}
}

// Row 7, over HTTP.
func TestAnApprovedCampaignSaysWhereItsSendingStands(t *testing.T) {
	s := newSite(t, fixedTexts("Merhaba {{first_name}}"))
	id := s.approved(t)
	says := func(want string) {
		t.Helper()
		var one campaign
		s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", id), "", 200, &one)
		var list struct{ Campaigns []campaign }
		s.send(t, "GET", "/api/campaigns", "", 200, &list)
		if one.StateText != want || list.Campaigns[0].StateText != want {
			t.Errorf("the page says %q, the list %q, want %q", one.StateText, list.Campaigns[0].StateText, want)
		}
		if one.State != "ready" || list.Campaigns[0].State != "ready" {
			t.Errorf("the state is %q and %q", one.State, list.Campaigns[0].State)
		}
	}
	says("Gönderiliyor")
	s.exec(t, "UPDATE messages SET state = 'sending' WHERE channel = 'email'")
	s.send(t, "POST", fmt.Sprintf("/api/campaigns/%d/stop", id), "", 200, nil)
	says("Durduruluyor")
	s.exec(t, "UPDATE messages SET state = 'sent' WHERE channel = 'email'")
	says("Durduruldu")

	id, version := s.ready(t, "Herkese indirim gönder")
	says("Hazır")
	p := s.approval(t, id)
	s.send(t, "POST", fmt.Sprintf("/api/campaigns/%d/approval", id),
		fmt.Sprintf(`{"version":%d,"list":%q,"repeats":[1]}`, version, p.List), 200, nil)
	s.exec(t, fmt.Sprintf("UPDATE messages SET state = 'sending' WHERE campaign_id = %d", id))
	s.exec(t, fmt.Sprintf("UPDATE messages SET state = 'sent' WHERE campaign_id = %d", id))
	says("Tamamlandı")
}
