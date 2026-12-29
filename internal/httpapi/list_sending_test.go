package httpapi_test

import (
	"fmt"
	"testing"
)

// Row 14: the list says which campaigns still have messages to send, so that
// the page knows when to read it again.
func TestTheListSaysWhichCampaignsAreBeingSent(t *testing.T) {
	s := newSite(t, fixedTexts("Merhaba {{first_name}}"))
	id := s.approved(t)
	other, _ := s.ready(t, "Herkese indirim gönder")
	sending := func(when string, want bool) {
		t.Helper()
		var list struct {
			Campaigns []struct {
				ID      int64
				Sending bool
			}
		}
		s.send(t, "GET", "/api/campaigns", "", 200, &list)
		if len(list.Campaigns) != 2 {
			t.Fatalf("%s: %d campaigns", when, len(list.Campaigns))
		}
		for _, c := range list.Campaigns {
			if c.Sending != (c.ID == id && want) {
				t.Errorf("%s: campaign %d sending %v (approved: %d, not approved: %d)", when, c.ID, c.Sending, id, other)
			}
		}
	}
	sending("queued", true)
	s.exec(t, "UPDATE messages SET state = 'sending' WHERE channel = 'email'")
	s.send(t, "POST", fmt.Sprintf("/api/campaigns/%d/stop", id), "", 200, nil)
	sending("stopping", true)
	s.exec(t, "UPDATE messages SET state = 'sent' WHERE channel = 'email'")
	sending("stopped", false)
}
