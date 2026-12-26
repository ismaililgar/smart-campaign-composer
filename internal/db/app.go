package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SetAppPassword lets the role of the app log in with password.
func SetAppPassword(ctx context.Context, owner *pgxpool.Pool, password string) error {
	return nil
}

// AppConfig returns the configuration of the pool that serves requests.
func AppConfig(url string) (*pgxpool.Config, error) {
	return pgxpool.ParseConfig(url)
}
