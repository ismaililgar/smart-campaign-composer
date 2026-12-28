package main

import (
	"context"
	"net"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"campaign-composer/internal/db/dbtest"
)

func TestSettingsTakeOnlyTheRoleOfTheWorker(t *testing.T) {
	s, err := read(func(env map[string]string) {
		env["WORKER_DATABASE_URL"] = "postgres://campaign_worker:s3cret-worker@postgres:5432/campaign"
	})
	if err != nil || s.app == nil {
		t.Errorf("with the URL of the worker: %v", err)
	}
	for name, value := range map[string]string{
		"the owner": ownerURL,
		"the app":   appURL,
		"no user":   "postgres://postgres:5432/campaign?password=s3cret",
		"not a URL": "s3cret",
	} {
		_, err := read(func(env map[string]string) { env["WORKER_DATABASE_URL"] = value })
		if err == nil || !strings.HasPrefix(err.Error(), "WORKER_DATABASE_URL") {
			t.Errorf("%s: %v, want an error that starts with the name", name, err)
		} else if strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%s: the error shows a password: %v", name, err)
		}
	}
}

// The password is one no other test sets, so that only the start of api can have
// given it: the lock keeps the tests of the worker, which set their own, away.
func TestLoginOfTheWorkerAfterTheStartOfTheAPI(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	address, err := url.Parse(getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	address.User = url.UserPassword("campaign_worker", "password-the-api-was-given")
	running(t, func(ctx context.Context, listen func() (net.Listener, error)) error {
		return run(ctx, func(name string) string {
			switch name {
			case "WORKER_DATABASE_URL":
				return address.String()
			case "SEED_PEOPLE":
				return ""
			}
			return getenv(name)
		}, listen)
	})

	conn, err := pgx.Connect(context.Background(), address.String())
	if err != nil {
		t.Fatalf("log in as the worker after the start of api: %v", err)
	}
	defer conn.Close(context.Background())
	var user string
	err = conn.QueryRow(context.Background(), "SELECT current_user").Scan(&user)
	if err != nil || user != "campaign_worker" {
		t.Errorf("logged in as %s: %v", user, err)
	}
}
