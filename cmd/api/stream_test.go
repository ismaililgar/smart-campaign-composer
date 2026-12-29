package main

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"campaign-composer/internal/db/dbtest"
)

// Row 7. The name starts with TestLogin because it sets the password of the role
// of the app.
func TestLoginOfTheProcessStoppedWithAnOpenStream(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	model := newWrites("ilkmetin")
	base, stop := serving(t, getenv, model)
	id := post(t, base, everyone)
	first := contentOf(t, base, id, "ready")

	model.hold.Store(true) // the production ends only when the process stops it
	produceContent(t, base, id, first.Version, 202)
	select {
	case <-model.held:
	case <-time.After(10 * time.Second):
		t.Fatal("the LLM was not asked")
	}
	client := &http.Client{Timeout: 10 * time.Second}
	response, err := client.Get(fmt.Sprintf("%s/api/campaigns/%d/content", base, id))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || response.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("the stream answers %d %q", response.StatusCode, response.Header.Get("Content-Type"))
	}
	body := bufio.NewReader(response.Body)
	if line, err := body.ReadString('\n'); err != nil || line != "event: text\n" {
		t.Fatalf("the stream starts with %q %v", line, err)
	}

	start := time.Now()
	if err := stop(); err != nil {
		t.Errorf("the process ended with %v", err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("it took %v to stop", took)
	}
	if _, err := io.ReadAll(body); err != nil {
		t.Errorf("the response did not end: %v", err)
	}
	base, _ = serving(t, getenv, newWrites("yenimetin"))
	if c := contentOf(t, base, id, "interrupted"); c.Content.SMS != "ilkmetin" {
		t.Errorf("the earlier text: %+v", c.Content)
	}
}
