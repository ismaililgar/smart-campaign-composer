// Package db holds the schema, the installation of the seed data and the
// queries of the application.
package db

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/person"
	"campaign-composer/internal/seed"
)

//go:embed migrations/*.sql
var migrations embed.FS

// setupLock is the advisory lock that lets one Setup or Migrate run at a time.
const setupLock = 7_316_001

// Setup applies pending migrations and, if there are no people yet, inserts the
// seed data for ref. It all happens in one transaction: an interrupted setup
// leaves nothing behind, and running it again or concurrently is harmless.
func Setup(ctx context.Context, pool *pgxpool.Pool, ref seed.Date) error {
	return install(ctx, pool, func(tx pgx.Tx) error {
		if err := insertSeed(ctx, tx, ref); err != nil {
			return fmt.Errorf("seed: %w", err)
		}
		return nil
	})
}

// Migrate applies pending migrations and adds no people, with the guarantees of
// Setup.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	return install(ctx, pool, func(pgx.Tx) error { return nil })
}

// install migrates the database and then runs rest, in one locked transaction.
func install(ctx context.Context, pool *pgxpool.Pool, rest func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// Released when the transaction ends.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", setupLock); err != nil {
			return fmt.Errorf("lock: %w", err)
		}
		if err := migrate(ctx, tx); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
		return rest(tx)
	})
}

func migrate(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations (name text PRIMARY KEY)")
	if err != nil {
		return err
	}
	files, err := fs.Glob(migrations, "migrations/*.sql") // sorted by name
	if err != nil {
		return err
	}
	for _, file := range files {
		var applied bool
		err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM schema_migrations WHERE name = $1)", file).Scan(&applied)
		if err != nil {
			return err
		}
		if applied {
			continue
		}
		sql, err := migrations.ReadFile(file)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (name) VALUES ($1)", file); err != nil {
			return err
		}
	}
	return nil
}

func insertSeed(ctx context.Context, tx pgx.Tx, ref seed.Date) error {
	var seeded bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM people)").Scan(&seeded); err != nil {
		return err
	}
	if seeded {
		return nil
	}

	var people, carts, orders [][]any
	for _, p := range seed.Generate(ref) {
		if err := person.Validate(p.FirstName, p.LastName, p.City); err != nil {
			return fmt.Errorf("person %d: %w", p.ID, err)
		}
		people = append(people, []any{
			p.ID, p.FirstName, p.LastName, p.City, p.Email, p.Phone,
			p.SMSPermission, p.EmailPermission, p.RegisteredAt,
		})
		for _, at := range p.CartAdditions {
			carts = append(carts, []any{p.ID, at})
		}
		for _, o := range p.Orders {
			orders = append(orders, []any{p.ID, o.OrderedAt, o.TotalKurus})
		}
	}

	for _, table := range []struct {
		name    string
		columns []string
		rows    [][]any
	}{
		{"people", []string{"id", "first_name", "last_name", "city", "email", "phone", "sms_permission", "email_permission", "registered_at"}, people},
		{"cart_additions", []string{"person_id", "added_at"}, carts},
		{"orders", []string{"person_id", "ordered_at", "total_kurus"}, orders},
	} {
		_, err := tx.CopyFrom(ctx, pgx.Identifier{table.name}, table.columns, pgx.CopyFromRows(table.rows))
		if err != nil {
			return fmt.Errorf("copy %s: %w", table.name, err)
		}
	}
	return nil
}
