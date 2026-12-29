package main

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
)

// settings is what api reads from its environment.
type settings struct {
	app   *pgxpool.Config // serves requests, as campaign_app
	owner *pgxpool.Config // migrates, and is closed before the server listens
	// worker names the password the role of the workers gets; nil: left as it is.
	worker *pgxpool.Config

	staticDir string
	seed      bool // add the fake people to an empty database

	llmKey     string // empty: the mock answers
	llmModel   string // empty: the default of the client
	llmBaseURL string // empty: the real API
}

// A name that goes into the log. A line break or a space would let it write
// lines of its own there.
var modelName = regexp.MustCompile(`^[A-Za-z0-9._@:-]{1,100}$`)

// readSettings reads and checks the environment. Its errors start with the name
// of the setting and never show a password.
func readSettings(getenv func(string) string) (settings, error) {
	var s settings
	var err error
	for _, name := range []string{"DATABASE_URL", "MIGRATION_DATABASE_URL", "STATIC_DIR"} {
		if getenv(name) == "" {
			return s, fmt.Errorf("%s is not set", name)
		}
	}
	s.staticDir = getenv("STATIC_DIR")
	if s.app, err = db.AppConfig(getenv("DATABASE_URL")); err != nil {
		return s, fmt.Errorf("DATABASE_URL: %w", err)
	}
	if s.owner, err = db.ParseURL(getenv("MIGRATION_DATABASE_URL")); err != nil {
		return s, fmt.Errorf("MIGRATION_DATABASE_URL: %w", err)
	}
	if url := getenv("WORKER_DATABASE_URL"); url != "" {
		if s.worker, err = db.WorkerConfig(url); err != nil {
			return s, fmt.Errorf("WORKER_DATABASE_URL: %w", err)
		}
	}
	switch getenv("SEED_PEOPLE") {
	case "true":
		s.seed = true
	case "", "false":
	default:
		return s, errors.New(`SEED_PEOPLE must be "true", "false" or empty`)
	}
	// A value read from a file often ends with a line break.
	s.llmKey = strings.TrimSpace(getenv("ANTHROPIC_API_KEY"))
	s.llmModel = strings.TrimSpace(getenv("ANTHROPIC_MODEL"))
	s.llmBaseURL = strings.TrimSpace(getenv("LLM_BASE_URL"))
	// No header takes a line break: every request would fail as if Claude were busy.
	if strings.ContainsFunc(s.llmKey, unicode.IsControl) {
		return s, errors.New("ANTHROPIC_API_KEY has a control character inside")
	}
	// Without a key the model is neither asked nor logged, so it stops nothing.
	// A name that begins like a key is one, put in the wrong setting.
	if s.llmKey != "" && s.llmModel != "" &&
		(!modelName.MatchString(s.llmModel) || strings.HasPrefix(strings.ToLower(s.llmModel), "sk-")) {
		return s, errors.New("ANTHROPIC_MODEL is not the name of a model")
	}
	if s.llmBaseURL != "" {
		// Neither the value nor the error of url.Parse, which quotes it, is
		// shown: it may hold a password, or a key put in the wrong setting.
		u, err := url.Parse(s.llmBaseURL)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" {
			return s, errors.New("LLM_BASE_URL must be an http or https URL with a host")
		}
	}
	return s, nil
}
