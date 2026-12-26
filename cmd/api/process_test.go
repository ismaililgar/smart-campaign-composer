package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db/dbtest"
)

// environment returns the settings of a process on a database of its own, with
// a pool of the test to look into it. The caller holds dbtest.LockAppRole.
func environment(t *testing.T) (*pgxpool.Pool, func(string) string) {
	t.Helper()
	observer := dbtest.New(t)
	address, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	address.Path = "/" + observer.Config().ConnConfig.Database
	// The name of its connections tells the owner of the process from the test's.
	query := address.Query()
	query.Set("application_name", "owner_of_the_process")
	owner := *address
	owner.RawQuery = query.Encode()
	app := *address
	app.User = url.UserPassword("campaign_app", "password-of-the-process")
	env := map[string]string{
		"DATABASE_URL":           app.String(),
		"MIGRATION_DATABASE_URL": owner.String(),
		"SEED_PEOPLE":            "true",
		"STATIC_DIR":             "unused",
	}
	return observer, func(name string) string { return env[name] }
}

// running starts a process with start on a free port and returns its address.
// stop ends it and returns what it returned.
func running(t *testing.T, start func(context.Context, func() (net.Listener, error)) error) (base string, stop func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	addresses := make(chan string, 1)
	listen := func() (net.Listener, error) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err == nil {
			addresses <- listener.Addr().String()
		}
		return listener, err
	}
	ended := make(chan error, 1)
	go func() { ended <- start(ctx, listen) }()
	stopped := false
	stop = func() error {
		if stopped {
			return nil
		}
		stopped = true
		cancel()
		select {
		case err := <-ended:
			return err
		case <-time.After(20 * time.Second):
			t.Error("the process did not stop")
			return nil
		}
	}
	t.Cleanup(func() { stop() })
	select {
	case address := <-addresses:
		return "http://" + address, stop
	case err := <-ended:
		stopped = true
		t.Fatalf("the process ended: %v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("the process does not listen")
	}
	return "", stop
}

// request sends one request and returns the status and the body.
func request(t *testing.T, method, address, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, address, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 20 * time.Second}
	response, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, address, err)
	}
	defer response.Body.Close()
	read, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(read)
}

// Test 1. The name starts with TestLogin because it sets the password of the
// role of the app.
func TestLoginOfTheProcessAnswersAsTheRoleOfTheApp(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, getenv := environment(t)
	database := observer.Config().ConnConfig.Database
	base, stop := running(t, func(ctx context.Context, listen func() (net.Listener, error)) error {
		return run(ctx, getenv, listen)
	})

	status, body := request(t, "GET", base+"/api/people/count", "")
	if status != 200 || strings.TrimSpace(body) != `{"count":5000}` {
		t.Fatalf("got %d %q, want 200 with 5000 people", status, body)
	}

	ctx := context.Background()
	var users []string
	err := observer.QueryRow(ctx, `SELECT coalesce(array_agg(DISTINCT usename::text), '{}') FROM pg_stat_activity
		WHERE datname = $1 AND query LIKE 'SELECT count(*) FROM people%' AND pid <> pg_backend_pid()`, database).Scan(&users)
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0] != "campaign_app" {
		t.Errorf("the count ran as %v, want campaign_app", users)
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

	if err := stop(); err != nil {
		t.Errorf("run ended with %v when stopped", err)
	}
}
