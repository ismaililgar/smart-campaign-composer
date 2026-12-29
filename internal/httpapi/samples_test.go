package httpapi_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// Row 14: names and texts, and nothing else of the people.
func TestTheApprovalShowsRealRecipientsWithoutTheirAddresses(t *testing.T) {
	s := newSite(t, fixedTexts("Merhaba {{first_name}}"))
	s.exec(t, `INSERT INTO people VALUES
		(1, 'Ada', 'Er', 'Van', 'a@x.example', '+900000000001', true, true, '2025-01-01'),
		(2, 'Canan', 'Öz', 'Van', 'b@x.example', '+900000000002', true, false, '2025-01-01')`)
	id, _ := s.ready(t, "Herkese indirim gönder")
	var got struct {
		Samples []map[string]string `json:"samples"`
	}
	body := s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d/approval", id), "", 200, &got)
	want := []map[string]string{
		{"name": "Canan Öz", "sms": "Merhaba Canan", "subject": "", "body": ""},
		{"name": "Ada Er", "sms": "Merhaba Ada", "subject": "konu", "body": "metin"},
	}
	if !reflect.DeepEqual(got.Samples, want) {
		t.Errorf("samples %v, want %v", got.Samples, want)
	}
	if strings.Contains(body, "example") || strings.Contains(body, "+90") {
		t.Errorf("an address in %s", body)
	}

	s.exec(t, "DELETE FROM people")
	var none struct {
		Samples json.RawMessage `json:"samples"`
	}
	s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d/approval", id), "", 200, &none)
	if string(none.Samples) != "[]" {
		t.Errorf("without recipients: %s, want []", none.Samples)
	}
}
