package db_test

// These tests log in as the app and set its password. A role belongs to the
// whole server, so make test-mutation, which runs copies of the tests against
// one server, leaves out every test named TestLogin.

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
)

const appPassword = "app-password"

func setAppPassword(t *testing.T, owner *pgxpool.Pool, password string) {
	t.Helper()
	if err := db.SetAppPassword(context.Background(), owner, password); err != nil {
		t.Fatalf("set the password of the app: %v", err)
	}
}

// login connects to the database of pool as the app.
func login(t *testing.T, pool *pgxpool.Pool, password string) (*pgx.Conn, error) {
	t.Helper()
	config := pool.Config().ConnConfig
	config.User, config.Password = "campaign_app", password
	conn, err := pgx.ConnectConfig(context.Background(), config)
	if err == nil {
		t.Cleanup(func() { conn.Close(context.Background()) })
	}
	return conn, err
}

// loggedIn sets up pool and returns a connection of the app to it.
func loggedIn(t *testing.T, pool *pgxpool.Pool) *pgx.Conn {
	t.Helper()
	setup(t, pool)
	setAppPassword(t, pool, appPassword)
	conn, err := login(t, pool, appPassword)
	if err != nil {
		t.Fatalf("log in as the app: %v", err)
	}
	return conn
}

// Test 1.
func TestLoginOfTheAppHasNoServerRights(t *testing.T) {
	dbtest.LockAppRole(t)
	conn := loggedIn(t, dbtest.New(t))

	var user, session string
	var powerful bool
	var memberships, owned int
	err := conn.QueryRow(context.Background(), `
		SELECT current_user, session_user,
			rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls,
			(SELECT count(*) FROM pg_auth_members WHERE member = r.oid),
			(SELECT count(*) FROM pg_shdepend
				WHERE refclassid = 'pg_authid'::regclass AND refobjid = r.oid AND deptype = 'o')
		FROM pg_roles r WHERE rolname = current_user`).Scan(&user, &session, &powerful, &memberships, &owned)
	if err != nil {
		t.Fatal(err)
	}
	if user != "campaign_app" || session != "campaign_app" || powerful || memberships != 0 || owned != 0 {
		t.Errorf("user %s, session %s, server rights %t, member of %d roles, owns %d objects",
			user, session, powerful, memberships, owned)
	}
}

// Test 2.
func TestLoginOfTheAppCannotChangeTheDatabase(t *testing.T) {
	dbtest.LockAppRole(t)
	owner := dbtest.New(t)
	conn := loggedIn(t, owner)

	var ownerName, table string
	if err := owner.QueryRow(context.Background(), "SELECT current_user").Scan(&ownerName); err != nil {
		t.Fatal(err)
	}
	statements := []string{
		"CREATE TABLE made (x int)",
		"CREATE TEMPORARY TABLE made (x int)",
		"CREATE SCHEMA made",
		"CREATE FUNCTION made() RETURNS int LANGUAGE sql RETURN 1",
		"CREATE DATABASE made_by_the_app",
		"CREATE ROLE made_by_the_app",
		"CREATE OR REPLACE FUNCTION is_valid_name(name text) RETURNS boolean LANGUAGE sql RETURN true",
		"SET ROLE " + pgx.Identifier{ownerName}.Sanitize(),
	}
	forEachRow(t, owner, "SELECT tablename FROM pg_tables WHERE schemaname = 'public'", []any{&table}, func() {
		name := pgx.Identifier{table}.Sanitize()
		statements = append(statements,
			"ALTER TABLE "+name+" ADD COLUMN made int",
			"DROP TABLE "+name+" CASCADE",
			"TRUNCATE "+name+" CASCADE")
	})

	for _, statement := range statements {
		var refused *pgconn.PgError
		_, err := conn.Exec(context.Background(), statement)
		if !errors.As(err, &refused) || refused.Code != "42501" { // insufficient_privilege
			t.Errorf("%s: %v, want insufficient privilege", statement, err)
		}
	}
}

// Test 6: the lock of Setup holds for one database, the password for the server.
func TestLoginPasswordCanBeSetFromManyDatabasesAtOnce(t *testing.T) {
	dbtest.LockAppRole(t)
	var pools []*pgxpool.Pool
	for range 8 {
		pools = append(pools, dbtest.New(t))
	}
	var wg sync.WaitGroup
	for _, pool := range pools {
		wg.Go(func() {
			if err := db.Setup(context.Background(), pool, refDay); err != nil {
				t.Errorf("setup: %v", err)
				return
			}
			for range 10 {
				if err := db.SetAppPassword(context.Background(), pool, appPassword); err != nil {
					t.Errorf("set the password of the app: %v", err)
					return
				}
			}
		})
	}
	wg.Wait()
	if _, err := login(t, pools[0], appPassword); err != nil {
		t.Errorf("log in as the app: %v", err)
	}
}

// Test 7.
func TestLoginPasswordFollowsTheSetting(t *testing.T) {
	dbtest.LockAppRole(t)
	pool := dbtest.New(t)
	loggedIn(t, pool)

	const changed = `new'pass\word`
	setAppPassword(t, pool, changed)

	if _, err := login(t, pool, changed); err != nil {
		t.Errorf("log in with the new password: %v", err)
	}
	var refused *pgconn.PgError
	if _, err := login(t, pool, appPassword); !errors.As(err, &refused) || refused.Code != "28P01" {
		t.Errorf("log in with the old password: %v, want invalid password", err)
	}
}
