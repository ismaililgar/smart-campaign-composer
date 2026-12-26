package main

import (
	"context"
	"net/url"
	"os"
	"testing"
	"time"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
)

// Test 14: the settings and the database of the process, put together. The name
// starts with TestLogin because it sets the password of the role of the app.
func TestLoginOfTheServerToItsDatabase(t *testing.T) {
	dbtest.LockAppRole(t)
	for name, c := range map[string]struct {
		seed   string
		people int
	}{
		"with the seed":    {"true", 5000},
		"without the seed": {"", 0},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			observer := dbtest.New(t)
			database := observer.Config().ConnConfig.Database
			address, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
			if err != nil {
				t.Fatal(err)
			}
			address.Path = "/" + database
			// The name of its connections tells the owner of the process from the test's.
			query := address.Query()
			query.Set("application_name", "owner_of_the_process")
			owner := *address
			owner.RawQuery = query.Encode()
			app := *address
			app.User = url.UserPassword("campaign_app", "password-of-the-server")
			env := map[string]string{
				"DATABASE_URL":           app.String(),
				"MIGRATION_DATABASE_URL": owner.String(),
				"SEED_PEOPLE":            c.seed,
				"STATIC_DIR":             "unused",
			}
			s, err := readSettings(func(name string) string { return env[name] })
			if err != nil {
				t.Fatal(err)
			}

			pool, err := openDatabase(ctx, s)
			if err != nil {
				t.Fatalf("open the database: %v", err)
			}
			defer pool.Close()

			var user, session string
			if err := pool.QueryRow(ctx, "SELECT current_user, session_user").Scan(&user, &session); err != nil {
				t.Fatalf("the pool of the server: %v", err)
			}
			if user != "campaign_app" || session != "campaign_app" {
				t.Errorf("the server is %s, session user %s; want campaign_app", user, session)
			}
			if got, err := db.NewStore(pool).CountPeople(ctx); got != c.people || err != nil {
				t.Errorf("CountPeople = %d, %v; want %d", got, err, c.people)
			}

			// The server ends a closed connection a moment later.
			var left int
			for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
				err := observer.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
					WHERE datname = $1 AND application_name = 'owner_of_the_process'`, database).Scan(&left)
				if err != nil {
					t.Fatal(err)
				}
				if left == 0 || time.Now().After(deadline) {
					break
				}
			}
			if left != 0 {
				t.Errorf("%d connections of the owner are left", left)
			}
		})
	}
}
