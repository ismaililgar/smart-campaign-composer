package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SetAppPassword lets the role of the app log in with password. owner must be
// allowed to change that role.
func SetAppPassword(ctx context.Context, owner *pgxpool.Pool, password string) error {
	return setPassword(ctx, owner, "campaign_app", password)
}

// SetWorkerPassword is SetAppPassword for the role of the worker.
func SetWorkerPassword(ctx context.Context, owner *pgxpool.Pool, password string) error {
	return setPassword(ctx, owner, "campaign_worker", password)
}

func setPassword(ctx context.Context, owner *pgxpool.Pool, role, password string) error {
	err := pgx.BeginFunc(ctx, owner, func(tx pgx.Tx) error {
		// The role belongs to the whole server, which the advisory lock of Setup
		// does not cover: without this lock, two databases changing it at once
		// fail with "tuple concurrently updated".
		if _, err := tx.Exec(ctx, "LOCK TABLE pg_authid IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return err
		}
		// ALTER ROLE takes no parameters, so the server quotes the password.
		var statement string
		err := tx.QueryRow(ctx, "SELECT format('ALTER ROLE %I LOGIN PASSWORD %L', $1::text, $2::text)",
			role, password).Scan(&statement)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, statement)
		return err
	})
	if err != nil {
		return fmt.Errorf("password of %s: %w", role, err)
	}
	return nil
}

// ParseURL returns the configuration of a pool for url. Its error leaves out
// what pgx says, which can quote the URL with the password in it.
func ParseURL(url string) (*pgxpool.Config, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("not a valid PostgreSQL connection URL")
	}
	return config, nil
}

// AppConfig returns the configuration of the pool that serves requests. url must
// name the role of the app, which has only the rights the app needs.
func AppConfig(url string) (*pgxpool.Config, error) {
	// If the network goes silent inside a transaction, the server keeps it, and
	// its locks, unless it ends it. Between two statements the app only works on
	// what it has read, far less than this.
	return roleConfig(url, "campaign_app", "10s")
}

// WorkerConfig is AppConfig for the worker.
func WorkerConfig(url string) (*pgxpool.Config, error) {
	// A worker holds locks that others wait for, and does nothing between two
	// statements of a transaction.
	return roleConfig(url, "campaign_worker", "1s")
}

// roleConfig is the configuration of a pool that logs in as role. idle is how
// long the server leaves a transaction waiting for its next statement.
func roleConfig(url, role, idle string) (*pgxpool.Config, error) {
	config, err := ParseURL(url)
	if err != nil {
		return nil, err
	}
	if config.ConnConfig.User != role {
		return nil, errors.New("the user must be " + role)
	}
	// Compiling a heavy rule just in time takes longer than it saves.
	config.ConnConfig.RuntimeParams["jit"] = "off"
	// The server ends a statement itself if the limit of the app, 5 s for a
	// count, is not enough.
	config.ConnConfig.RuntimeParams["statement_timeout"] = "6s"
	config.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = idle
	return config, nil
}
