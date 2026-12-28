package provider

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// createLock is the advisory lock that lets one Prepare at a time create the
// role and the database.
const createLock = 7_316_004

// Prepare makes the role and the database that own names, if they are missing,
// with the rights of owner, and brings the database up to date.
func Prepare(ctx context.Context, owner *pgx.ConnConfig, own *pgxpool.Config) error {
	// Without the clock of the machine nothing could be judged.
	if _, _, err := machineNow(); err != nil {
		return err
	}
	if err := create(ctx, owner, own.ConnConfig.User, own.ConnConfig.Password, own.ConnConfig.Database); err != nil {
		return fmt.Errorf("role and database of the provider: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, own)
	if err != nil {
		return fmt.Errorf("database of the provider: %w", err)
	}
	defer pool.Close()
	if err := Migrate(ctx, pool); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}

func create(ctx context.Context, owner *pgx.ConnConfig, role, password, database string) error {
	conn, err := pgx.ConnectConfig(ctx, owner)
	if err != nil {
		return err
	}
	// Closing the connection releases the lock. CREATE DATABASE cannot run in a
	// transaction, so the lock is one of the session.
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", createLock); err != nil {
		return err
	}
	var roleExists, databaseExists bool
	err = conn.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_roles WHERE rolname = $1),
		EXISTS (SELECT FROM pg_database WHERE datname = $2)`, role, database).Scan(&roleExists, &databaseExists)
	if err != nil {
		return err
	}

	// These statements take no parameters, so the server quotes the names (%I)
	// and the password (%L). A format uses as many of the two as it needs.
	run := func(format, first, second string) error {
		var statement string
		err := conn.QueryRow(ctx, "SELECT format($1, $2::text, $3::text)", format, first, second).Scan(&statement)
		if err != nil {
			return err
		}
		_, err = conn.Exec(ctx, statement)
		return err
	}
	if !roleExists {
		if err := run("CREATE ROLE %I", role, ""); err != nil {
			return err
		}
	}
	if err := run("ALTER ROLE %I LOGIN PASSWORD %L", role, password); err != nil {
		return err
	}
	if !databaseExists {
		if err := run("CREATE DATABASE %I OWNER %I", database, role); err != nil {
			return err
		}
	}
	// Without this every role of the server, the app's too, could connect.
	return run("REVOKE CONNECT ON DATABASE %I FROM PUBLIC", database, "")
}
