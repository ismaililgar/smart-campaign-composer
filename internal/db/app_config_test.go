package db_test

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
)

// Test 8.
func TestLoginOfTheAppHasJITOff(t *testing.T) {
	dbtest.LockAppRole(t)
	owner := dbtest.New(t)
	setup(t, owner)
	setAppPassword(t, owner, appPassword)
	name := owner.Config().ConnConfig.Database
	exec(t, owner, "ALTER DATABASE "+name+" SET jit = on")

	address, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	address.User, address.Path = url.UserPassword("campaign_app", appPassword), "/"+name
	config, err := db.AppConfig(address.String())
	if err != nil {
		t.Fatalf("configuration of the app: %v", err)
	}
	app, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatalf("pool of the app: %v", err)
	}
	defer app.Close()

	var jit string
	if err := app.QueryRow(context.Background(), "SHOW jit").Scan(&jit); err != nil {
		t.Fatal(err)
	}
	if jit != "off" {
		t.Errorf("jit is %s on a connection of the app, want off", jit)
	}
}

// Test 13, the user in the URL of the app.
func TestAppConfigTakesOnlyTheRoleOfTheApp(t *testing.T) {
	config, err := db.AppConfig("postgres://campaign_app:s3cret@postgres:5432/campaign")
	if err != nil {
		t.Fatalf("the URL of the app: %v", err)
	}
	if got := config.ConnConfig; got.User != "campaign_app" || got.Password != "s3cret" || got.Database != "campaign" {
		t.Errorf("user %s, password %s, database %s", got.User, got.Password, got.Database)
	}

	for name, address := range map[string]string{
		"the owner":          "postgres://app:s3cret@postgres:5432/campaign",
		"no user":            "postgres://postgres:5432/campaign?password=s3cret",
		"an unreadable port": "postgres://campaign_app:s3cret@postgres:port/campaign",
		"not a URL":          "s3cret",
	} {
		_, err := db.AppConfig(address)
		if err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%s: the error shows the password: %v", name, err)
		}
	}
}
