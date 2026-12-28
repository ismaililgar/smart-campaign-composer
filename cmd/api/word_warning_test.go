package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/mockllm"
)

// 23, row 9: the mock never writes such a text, so it is put into the database.
func TestLoginOfTheProcessWarningAboutAWordNumberAtEveryRead(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, getenv := environment(t)
	base, _ := serving(t, getenv, mockllm.New())
	var id int64
	if err := observer.QueryRow(context.Background(), `INSERT INTO campaigns
		(brief, state, rule, sms_text, email_subject, email_body)
		VALUES ('500 TL altı ürünleri duyur', 'ready', '{"version":1,"everyone":true}',
		'6 ürün sizi bekliyor', 'konu', 'metin') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	want := []string{"SMS: 6 için brief'te yalnızca “altı” sözcüğü var; orada bir sayı olmayabilir."}
	for read := range 2 {
		status, body := request(t, "GET", fmt.Sprintf("%s/api/campaigns/%d", base, id), "")
		var c struct {
			Content struct{ Warnings []string }
		}
		if status != 200 || json.Unmarshal([]byte(body), &c) != nil {
			t.Fatalf("read %d: %d %s", read, status, body)
		}
		if !slices.Equal(c.Content.Warnings, want) {
			t.Errorf("read %d: %q, want %q", read, c.Content.Warnings, want)
		}
	}
}
