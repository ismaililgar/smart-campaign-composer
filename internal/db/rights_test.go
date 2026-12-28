package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"campaign-composer/internal/segment"
)

// Rows 27 and 49: the app cannot remove a campaign or what was queued for it.
func TestTheAppCannotRemoveCampaignsOrMessages(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, customer{})
	id := readyCampaign(t, f.store, "a brief", segment.Everyone()).ID
	_, err := f.pool.Exec(ctx, `INSERT INTO messages (campaign_id, person_id, channel, address, subject, body)
		VALUES ($1, 1, 'sms', '+9000', '', 'a')`, id)
	if err != nil {
		t.Fatal(err)
	}
	exec(t, f.pool, "UPDATE campaigns SET approved_at = now()")
	app := asApp(t, f.pool)
	for _, statement := range []string{
		"UPDATE messages SET body = 'b'", "DELETE FROM messages", "TRUNCATE messages",
		"DELETE FROM campaigns", "TRUNCATE campaigns", "TRUNCATE campaigns CASCADE",
	} {
		_, err := app.Exec(ctx, statement)
		var refused *pgconn.PgError
		if !errors.As(err, &refused) || refused.Code != "42501" {
			t.Errorf("%s: %v, want it refused for the app", statement, err)
		}
	}
	if n := queryInt(t, f.pool, "SELECT count(*) FROM messages WHERE body = 'a'"); n != 1 {
		t.Errorf("%d messages are left, want 1", n)
	}
	if n := queryInt(t, f.pool, "SELECT count(*) FROM campaigns"); n != 1 {
		t.Errorf("%d campaigns are left, want 1", n)
	}
}
