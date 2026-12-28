package main

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/provider"
)

// settings is what mock-provider reads from its environment.
type settings struct {
	own     *pgxpool.Config // serves requests, on a database of its own
	owner   *pgx.ConnConfig // makes that database, and is closed before the server listens
	options provider.Options
}

// readSettings reads and checks the environment. Its errors start with the name
// of the setting and never show a password.
func readSettings(getenv func(string) string) (settings, error) {
	var s settings
	for _, name := range []string{"PROVIDER_DATABASE_URL", "PROVIDER_OWNER_DATABASE_URL"} {
		if getenv(name) == "" {
			return s, fmt.Errorf("%s is not set", name)
		}
	}
	own, err := db.ParseURL(getenv("PROVIDER_DATABASE_URL"))
	if err != nil {
		return s, fmt.Errorf("PROVIDER_DATABASE_URL: %w", err)
	}
	owner, err := db.ParseURL(getenv("PROVIDER_OWNER_DATABASE_URL"))
	if err != nil {
		return s, fmt.Errorf("PROVIDER_OWNER_DATABASE_URL: %w", err)
	}
	s.own, s.owner = own, owner.ConnConfig
	// At the start the password of this role is set and everyone else is shut
	// out of this database: neither may belong to the app or to the owner.
	switch user := own.ConnConfig.User; {
	case user == s.owner.User || user == "campaign_app":
		return s, errors.New("PROVIDER_DATABASE_URL: the provider needs a role of its own")
	case own.ConnConfig.Database == "" || own.ConnConfig.Database == s.owner.Database:
		return s, errors.New("PROVIDER_DATABASE_URL: the provider needs a database of its own")
	}
	s.options, err = provider.ReadOptions(getenv)
	return s, err
}
