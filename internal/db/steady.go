package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// KeepTime moves the steady clock on until ctx ends.
func KeepTime(ctx context.Context, pool *pgxpool.Pool) { <-ctx.Done() }
