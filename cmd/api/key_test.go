package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"campaign-composer/internal/db/dbtest"
)

// Row 46, through the process as it runs. The name starts with TestLogin because
// it sets the password of the role of the app.
func TestLoginOfTheProcessKeepsOneCampaignForAKey(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	base, _ := running(t, func(ctx context.Context, listen func() (net.Listener, error)) error {
		return run(ctx, getenv, listen)
	})
	send := func() (int, string) {
		req, err := http.NewRequest("POST", base+"/api/campaigns", strings.NewReader(`{"brief":"Herkese indirim gönder"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Idempotency-Key", "7d9a3f2e-1b4c-4a8d-9e6f-0c5b2a1d8e47")
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, string(body)
	}
	first, id := send()
	again, same := send()
	if first != 201 || again != 200 || id != same {
		t.Errorf("got %d %s then %d %s, want 201 and 200 with one id", first, id, again, same)
	}
}
