package httpapi_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"testing"
)

// Row 23, over HTTP.
func TestACampaignTellsItsProgressOnceApproved(t *testing.T) {
	s := newSite(t, fixedTexts("Merhaba {{first_name}}"))
	s.exec(t, `INSERT INTO people VALUES
		(1, 'Ada', 'Er', 'Van', 'a@x.example', '+900000000001', true, true, '2025-01-01'),
		(2, 'Can', 'Er', 'Van', 'b@x.example', '+900000000002', true, false, '2025-01-01')`)
	id, version := s.ready(t, "Herkese indirim gönder")
	path := fmt.Sprintf("/api/campaigns/%d", id)
	read := func() map[string]any {
		t.Helper()
		var c map[string]any
		rec := s.request("GET", path, "", nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || rec.Code != 200 {
			t.Fatalf("campaign: %d %s", rec.Code, rec.Body)
		}
		return c
	}
	if got, there := read()["progress"]; there {
		t.Errorf("not approved: progress %v", got)
	}
	p := s.approval(t, id)
	body := fmt.Sprintf(`{"version":%d,"list":%q,"repeats":[]}`, version, p.List)
	if rec := s.request("POST", path+"/approval", body, nil); rec.Code != 200 {
		t.Fatalf("approval: %d %s", rec.Code, rec.Body)
	}
	progress := func(queued, sending, sent, failed, skipped, uncertain float64, completed bool) {
		t.Helper()
		want := map[string]any{"queued": queued, "sending": sending, "sent": sent, "failed": failed,
			"skipped": skipped, "uncertain": uncertain, "completed": completed}
		if got, ok := read()["progress"].(map[string]any); !ok || !maps.Equal(got, want) {
			t.Errorf("progress %v, want %v", got, want)
		}
	}
	progress(3, 0, 0, 0, 0, 0, false)
	s.exec(t, `UPDATE messages SET state = 'sending'`)
	progress(0, 3, 0, 0, 0, 0, false)
	s.exec(t, `UPDATE messages SET state = 'sent' WHERE person_id = 2`)
	s.exec(t, `UPDATE messages SET state = 'failed' WHERE person_id = 1 AND channel = 'sms'`)
	progress(0, 1, 1, 1, 0, 0, false)
	s.exec(t, `UPDATE messages SET state = 'uncertain' WHERE state = 'sending'`)
	progress(0, 0, 1, 1, 0, 1, true)
}
