package main

import (
	"errors"
	"fmt"
	"net/url"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
)

// settings is what worker reads from its environment.
type settings struct {
	database    *pgxpool.Config // as campaign_worker
	providerURL string
}

// readSettings reads and checks the environment. Its errors start with the name
// of the setting and never show a password.
func readSettings(getenv func(string) string) (settings, error) {
	var s settings
	for _, name := range []string{"DATABASE_URL", "PROVIDER_URL"} {
		if getenv(name) == "" {
			return s, fmt.Errorf("%s is not set", name)
		}
	}
	var err error
	if s.database, err = db.WorkerConfig(getenv("DATABASE_URL")); err != nil {
		return s, fmt.Errorf("DATABASE_URL: %w", err)
	}
	// What the parser says is left out: it quotes the URL.
	s.providerURL = getenv("PROVIDER_URL")
	u, err := url.Parse(s.providerURL)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return s, errors.New("PROVIDER_URL is not an http or https URL with a host")
	}
	return s, nil
}
