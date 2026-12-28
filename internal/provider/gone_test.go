package provider_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/provider"
)

// Rows 9, 14. A request that arrived is handled to the end, also when its sender
// leaves while it waits for its turn.
func TestARequestWhoseSenderLeavesIsHandledToTheEnd(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := database(t)
	base := serving(t, pool, provider.Options{})

	holder, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback(ctx)
	if _, err := holder.Exec(ctx, "SELECT FROM channels WHERE name = 'sms' FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	impatient := &http.Client{Timeout: 300 * time.Millisecond}
	if _, err := impatient.Post(base+"/messages", "application/json", strings.NewReader(text(sms("left")))); err == nil {
		t.Fatal("answered while the channel was held")
	}
	time.Sleep(300 * time.Millisecond) // the provider notices that the sender has gone
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var recorded, stored int
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		err := pool.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM requests WHERE key = 'left' AND outcome = 'accepted'),
			(SELECT count(*) FROM messages WHERE key = 'left')`).Scan(&recorded, &stored)
		if err != nil {
			t.Fatal(err)
		}
		if recorded == 1 && stored == 1 || time.Now().After(deadline) {
			break
		}
	}
	if recorded != 1 || stored != 1 {
		t.Errorf("%d requests recorded as accepted and %d messages stored, want 1 and 1", recorded, stored)
	}
}
