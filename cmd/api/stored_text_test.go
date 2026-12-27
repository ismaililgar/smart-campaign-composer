package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/llm"
)

// countedWrites counts the content calls of writes.
type countedWrites struct {
	writes
	asked *atomic.Int32
}

func (c countedWrites) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	if r.Output != nil {
		c.asked.Add(1)
	}
	return c.writes.Respond(ctx, r)
}

// Row 31: the text is stored and the answer to the write never arrives. The
// name starts with TestLogin because it sets the password of the role of the app.
func TestLoginOfTheProcessThatLosesTheAnswerToAStoredText(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, direct := environment(t)
	p, getenv := proxied(t, direct)
	model := countedWrites{newWrites("kalanmetin"), &atomic.Int32{}}
	base, _ := serving(t, getenv, model)
	id := earlier(t, observer)

	caught := p.catch("kalanmetin", true)
	produceContent(t, base, id, 1, 202)
	h := wait(t, caught)
	var version int
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var stored bool
		err := observer.QueryRow(context.Background(), `SELECT sms_text = 'kalanmetin' AND email_body = 'kalanmetin',
			version FROM campaigns WHERE id = $1`, id).Scan(&stored, &version)
		if err != nil {
			t.Fatal(err)
		}
		if stored {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the text is not stored")
		}
	}
	h.client.Close() // the answer never comes

	// The connection that was cut may make a request fail once.
	var c contentNow
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		status, body := request(t, "GET", fmt.Sprintf("%s/api/campaigns/%d", base, id), "")
		if status == 200 && json.Unmarshal([]byte(body), &c) == nil && c.Content != nil && c.Content.State == "ready" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("got %d %s, want a ready content", status, body)
		}
	}
	if c.Version != version || c.Content.SMS != "kalanmetin" || c.Content.Body != "kalanmetin" {
		t.Errorf("got %+v with version %d, want the stored text with %d", c.Content, c.Version, version)
	}
	approveAgain(t, base, id, approvalBody(t, base, id, c.Version))
	var messages, other, attempts int
	err := observer.QueryRow(context.Background(), `SELECT count(*), count(*) FILTER (WHERE body <> 'kalanmetin'),
		(SELECT content_attempt FROM campaigns WHERE id = $1) FROM messages WHERE campaign_id = $1`, id).
		Scan(&messages, &other, &attempts)
	if err != nil || messages == 0 || other != 0 || attempts != 1 || model.asked.Load() != 1 {
		t.Errorf("%d messages, %d with another text, %d attempts, %d calls, %v; want one production",
			messages, other, attempts, model.asked.Load(), err)
	}
}
