package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SetAppPassword lets the role of the app log in with password. owner must be
// allowed to change that role.
func SetAppPassword(ctx context.Context, owner *pgxpool.Pool, password string) error {
	err := pgx.BeginFunc(ctx, owner, func(tx pgx.Tx) error {
		// The role belongs to the whole server, which the advisory lock of Setup
		// does not cover: without this lock, two databases changing it at once
		// fail with "tuple concurrently updated".
		if _, err := tx.Exec(ctx, "LOCK TABLE pg_authid IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return err
		}
		// ALTER ROLE takes no parameters, so the server quotes the password.
		var statement string
		err := tx.QueryRow(ctx, "SELECT format('ALTER ROLE campaign_app LOGIN PASSWORD %L', $1::text)",
			password).Scan(&statement)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, statement)
		return err
	})
	if err != nil {
		return fmt.Errorf("password of campaign_app: %w", err)
	}
	return nil
}

// AppConfig returns the configuration of the pool that serves requests.
func AppConfig(url string) (*pgxpool.Config, error) {
	return pgxpool.ParseConfig(url)
}
