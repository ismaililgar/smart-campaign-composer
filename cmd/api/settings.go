package main

import "github.com/jackc/pgx/v5/pgxpool"

// settings is what api reads from its environment.
type settings struct {
	app, owner *pgxpool.Config
	staticDir  string
	seed       bool
}

// readSettings reads and checks the environment.
func readSettings(getenv func(string) string) (settings, error) {
	return settings{}, nil
}
