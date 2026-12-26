package main

import (
	"strings"
	"testing"
)

const (
	appURL   = "postgres://campaign_app:s3cret-app@postgres:5432/campaign"
	ownerURL = "postgres://app:s3cret-owner@postgres:5432/campaign"
)

// read reads the settings of a complete environment after change has had it.
func read(change func(env map[string]string)) (settings, error) {
	env := map[string]string{
		"DATABASE_URL":           appURL,
		"MIGRATION_DATABASE_URL": ownerURL,
		"STATIC_DIR":             "/app/web",
	}
	change(env)
	return readSettings(func(name string) string { return env[name] })
}

func TestSettingsKeepTheAppAndTheOwnerApart(t *testing.T) {
	s, err := read(func(map[string]string) {})
	if err != nil {
		t.Fatal(err)
	}
	if s.app == nil || s.owner == nil {
		t.Fatal("a database configuration is missing")
	}
	app, owner := s.app.ConnConfig, s.owner.ConnConfig
	if app.User != "campaign_app" || app.Password != "s3cret-app" || owner.User != "app" || owner.Password != "s3cret-owner" {
		t.Errorf("app %s:%s, owner %s:%s", app.User, app.Password, owner.User, owner.Password)
	}
	if s.staticDir != "/app/web" {
		t.Errorf("static directory %q", s.staticDir)
	}
}

// Test 12.
func TestSeedOnlyWhenTheSettingAsksForIt(t *testing.T) {
	for value, want := range map[string]bool{"": false, "false": false, "true": true} {
		s, err := read(func(env map[string]string) { env["SEED_PEOPLE"] = value })
		if err != nil || s.seed != want {
			t.Errorf("SEED_PEOPLE=%q: seed %t, %v; want %t", value, s.seed, err, want)
		}
	}
	for _, value := range []string{"1", "yes", "TRUE"} {
		_, err := read(func(env map[string]string) { env["SEED_PEOPLE"] = value })
		if err == nil || !strings.Contains(err.Error(), "SEED_PEOPLE") {
			t.Errorf("SEED_PEOPLE=%q: %v; want an error that names it", value, err)
		}
	}
}

// Test 13.
func TestStartupStopsOnAWrongDatabaseSetting(t *testing.T) {
	for name, c := range map[string]struct{ setting, value string }{
		"no owner URL":            {"MIGRATION_DATABASE_URL", ""},
		"an unreadable owner URL": {"MIGRATION_DATABASE_URL", "s3cret-owner"},
		"no app URL":              {"DATABASE_URL", ""},
		"the owner for requests":  {"DATABASE_URL", ownerURL},
		"no static directory":     {"STATIC_DIR", ""},
	} {
		_, err := read(func(env map[string]string) { env[c.setting] = c.value })
		switch {
		case err == nil:
			t.Errorf("%s: accepted", name)
		case !strings.HasPrefix(err.Error(), c.setting):
			t.Errorf("%s: %v; want an error that names %s", name, err, c.setting)
		case strings.Contains(err.Error(), "s3cret"):
			t.Errorf("%s: the error shows a password: %v", name, err)
		}
	}
}
