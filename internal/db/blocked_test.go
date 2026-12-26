package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/segment"
)

// Test 29. The connections are configured as those of the process are.
func TestABlockedCountEndsInTheDatabaseToo(t *testing.T) {
	ctx := context.Background()
	owner := dbtest.New(t)
	if err := db.Migrate(ctx, owner); err != nil {
		t.Fatal(err)
	}
	asProcess, err := db.AppConfig("postgres://campaign_app@localhost/campaign")
	if err != nil {
		t.Fatal(err)
	}
	config := owner.Config()
	for name, value := range asProcess.ConnConfig.RuntimeParams {
		config.ConnConfig.RuntimeParams[name] = value
	}
	config.ConnConfig.RuntimeParams["role"] = "campaign_app"
	app, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	store := db.NewStore(app)

	lock, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lock.Rollback(ctx) })
	if _, err := lock.Exec(ctx, "LOCK TABLE people IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	running := func() int {
		return queryInt(t, owner, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()
			AND state = 'active' AND pid <> pg_backend_pid() AND query LIKE '%FILTER (WHERE matched%'`)
	}

	limited, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	if _, err := store.CountRecipients(limited, segment.Everyone(), time.Now()); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("our limit: %v", err)
	}
	for deadline := time.Now().Add(3 * time.Second); running() != 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the cancelled count still runs in the database")
		}
	}

	// Without our cancelling, the server ends it after 6 s.
	long, cancelLong := context.WithTimeout(ctx, 20*time.Second)
	defer cancelLong()
	start := time.Now()
	_, err = store.CountRecipients(long, segment.Everyone(), time.Now())
	var stopped *pgconn.PgError
	if !errors.As(err, &stopped) || stopped.Code != "57014" {
		t.Errorf("got %v, want the statement to be cancelled by the server", err)
	}
	if took := time.Since(start); took < 5*time.Second || took > 10*time.Second {
		t.Errorf("the server took %v, want about 6 s", took)
	}
	if running() != 0 {
		t.Error("the count still runs")
	}
}
