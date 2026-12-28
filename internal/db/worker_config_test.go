package db_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
)

func TestWorkerConfigTakesOnlyTheRoleOfTheWorker(t *testing.T) {
	t.Parallel()
	config, err := db.WorkerConfig("postgres://campaign_worker:s3cret@postgres:5432/campaign")
	if err != nil {
		t.Fatalf("the URL of the worker: %v", err)
	}
	if got := config.ConnConfig; got.User != "campaign_worker" || got.Password != "s3cret" || got.Database != "campaign" {
		t.Errorf("user %s, password %s, database %s", got.User, got.Password, got.Database)
	}
	for name, address := range map[string]string{
		"the owner":          "postgres://app:s3cret@postgres:5432/campaign",
		"the app":            "postgres://campaign_app:s3cret@postgres:5432/campaign",
		"no user":            "postgres://postgres:5432/campaign?password=s3cret",
		"an unreadable port": "postgres://campaign_worker:s3cret@postgres:port/campaign",
		"not a URL":          "s3cret",
	} {
		_, err := db.WorkerConfig(address)
		if err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%s: the error shows the password: %v", name, err)
		}
	}
}

// What the configuration asks of the server, tried on a connection of the owner.
func TestWorkerConfigLimitsStatementsAndIdleTransactions(t *testing.T) {
	t.Parallel()
	config, err := db.WorkerConfig("postgres://campaign_worker:s3cret@postgres:5432/campaign")
	if err != nil {
		t.Fatalf("the URL of the worker: %v", err)
	}
	owner, err := pgxpool.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range config.ConnConfig.RuntimeParams {
		owner.ConnConfig.RuntimeParams[name] = value
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for name, want := range map[string]string{"statement_timeout": "6s", "idle_in_transaction_session_timeout": "1s"} {
		var got string
		if err := pool.QueryRow(context.Background(), "SELECT current_setting($1)", name).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s = %s, want %s", name, got, want)
		}
	}
}
