package provider

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Settle waits until every message that a provider before this one left being
// committed is decided: a judging holds the row of its channel until the end of
// its commit, also if its process has gone.
func Settle(ctx context.Context, pool *pgxpool.Pool) error {
	// One statement is one transaction: the rows are let go at once. A judging
	// locks one row, so it cannot wait for this and be waited for.
	if _, err := pool.Exec(ctx, "SELECT FROM channels ORDER BY name FOR UPDATE"); err != nil {
		return fmt.Errorf("wait for the messages left being committed: %w", err)
	}
	return nil
}
