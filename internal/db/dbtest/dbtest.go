// Package dbtest gives a test its own empty database on a real PostgreSQL.
package dbtest

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// New creates an empty database, dropped when the test ends. A missing server
// fails the test: database tests are never skipped silently.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("TEST_DATABASE_URL is not set; run the tests with make test")
	}
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect to test server: %v", err)
	}
	t.Cleanup(func() { admin.Close(ctx) })

	name := fmt.Sprintf("test_%d", rand.Uint64())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop database: %v", err)
		}
	})

	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	config.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("connect to %s: %v", name, err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// appRoleLock is the advisory lock of the tests that share the role of the app.
const appRoleLock = 7_316_002

// LockAppRole lets one test at a time, and none of ShareAppRole beside it, set the
// password of campaign_app or log in with it: the role belongs to the whole server, and the test binaries of the
// packages run at the same time. Call it first in the test, so that the lock is
// released after every other cleanup.
func LockAppRole(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	// Advisory locks are per database: every test takes this one in the database
	// TEST_DATABASE_URL names.
	conn, err := pgx.Connect(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatalf("connect to test server: %v", err)
	}
	t.Cleanup(func() { conn.Close(ctx) }) // closing releases the lock
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", appRoleLock); err != nil {
		t.Fatalf("lock the role of the app: %v", err)
	}
}

// ShareAppRole is LockAppRole for tests that may run at the same time, because
// they give campaign_app the same password: the one of environment in cmd/api.
// They and the tests of LockAppRole wait for each other.
func ShareAppRole(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatalf("connect to test server: %v", err)
	}
	t.Cleanup(func() { conn.Close(ctx) })
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock_shared($1)", appRoleLock); err != nil {
		t.Fatalf("lock the role of the app: %v", err)
	}
}
