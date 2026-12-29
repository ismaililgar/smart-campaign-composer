package db_test

import (
	"context"
	"os"
	"testing"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
)

// Row 17: until now only the mock has answered. An approved campaign refuses
// every change, and gets its names all the same.
func TestCampaignsFromBeforeWereMadeByTheMock(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := dbtest.New(t)
	exec(t, pool, "CREATE TABLE schema_migrations (name text PRIMARY KEY)")
	files, err := os.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file.Name() > "014" {
			break
		}
		sql, err := os.ReadFile("migrations/" + file.Name())
		if err != nil {
			t.Fatal(err)
		}
		exec(t, pool, string(sql))
		exec(t, pool, "INSERT INTO schema_migrations (name) VALUES ('migrations/"+file.Name()+"')")
	}
	const everyone = `'{"operator":"and","children":[]}'`
	exec(t, pool, `
		INSERT INTO campaigns (brief, state, rule, sms_text) VALUES ('texts', 'ready', `+everyone+`, 'SMS');
		INSERT INTO campaigns (brief, state, rule) VALUES ('no texts', 'ready', `+everyone+`);
		INSERT INTO campaigns (brief, state) VALUES ('failed', 'failed');
		INSERT INTO campaigns (brief, state, rule, sms_text, approved_at) VALUES ('approved', 'ready', `+everyone+`, 'SMS', now())`)
	setup(t, pool)

	list, err := db.NewStore(asApp(t, pool)).Campaigns(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]string{
		"texts": {"mock", "mock"}, "no texts": {"mock", ""}, "failed": {"", ""}, "approved": {"mock", "mock"},
	}
	if len(list) != len(want) {
		t.Errorf("%d campaigns, want %d", len(list), len(want))
	}
	for _, c := range list {
		if got := [2]string{c.SegmentBy, c.ContentBy}; got != want[c.Brief] {
			t.Errorf("%s: segment and texts by %q, want %q", c.Brief, got, want[c.Brief])
		}
	}
}
