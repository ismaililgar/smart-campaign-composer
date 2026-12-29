package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store runs the application's queries.
type Store struct {
	pool *pgxpool.Pool
	// Model is the LLM whose calls and results this store records. It is set
	// before the first query and holds for the life of the process.
	Model string
}

// NewStore returns a Store using pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// CountPeople returns the number of people in the system.
func (s *Store) CountPeople(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, "SELECT count(*) FROM people").Scan(&n)
	return n, err
}

// Ping reports whether the database answers.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}
