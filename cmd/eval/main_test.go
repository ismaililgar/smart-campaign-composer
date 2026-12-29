package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"campaign-composer/internal/db/dbtest"
)

const key = "sk-ant-test-THEKEY"

// api is a server that refuses every request and quotes the key.
func api(t *testing.T) (address string, asked *atomic.Int32) {
	t.Helper()
	asked = &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprintf(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid key %s"}}`, key)
	}))
	t.Cleanup(server.Close)
	return server.URL, asked
}

// start runs the program and returns what it printed and the files it left.
func start(t *testing.T, dir string, env map[string]string) (printed string, files map[string]string, err error) {
	t.Helper()
	u, parseErr := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	u.Path = dbtest.New(t).Config().ConnConfig.Database
	all := map[string]string{"EVAL_DATABASE_URL": u.String(), "EVAL_RESULTS": dir}
	for name, value := range env {
		all[name] = value
	}
	var out bytes.Buffer
	err = run(context.Background(), func(name string) string { return all[name] }, &out)
	files = map[string]string{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		data, readErr := os.ReadFile(filepath.Join(dir, e.Name()))
		if readErr != nil {
			t.Fatal(readErr)
		}
		files[e.Name()] = string(data)
	}
	return out.String(), files, err
}

func TestWithoutAKeyTheMockIsMeasured(t *testing.T) {
	address, asked := api(t)
	for name, env := range map[string]map[string]string{
		"no key":          {"LLM_BASE_URL": address},
		"a key of spaces": {"LLM_BASE_URL": address, "ANTHROPIC_API_KEY": " \n"},
		"a key, but the mock is wanted": {
			"LLM_BASE_URL": address, "ANTHROPIC_API_KEY": key, "EVAL_MOCK": "1", "EVAL_SPEND": "yes"},
	} {
		dir := t.TempDir()
		for range 2 { // a second run replaces the first
			printed, files, err := start(t, dir, env)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if len(files) != 2 || !strings.Contains(files["mock.md"], "does not measure Claude") ||
				!strings.Contains(printed, "does not measure Claude") || strings.Count(files["mock.jsonl"], "\n") < 25 {
				t.Errorf("%s: %s", name, printed)
			}
		}
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("%d requests to the API", n)
	}
}

func TestAKeyAloneSpendsNothing(t *testing.T) {
	address, asked := api(t)
	for _, word := range []string{"", "no", "true"} {
		printed, files, err := start(t, t.TempDir(), map[string]string{
			"LLM_BASE_URL": address, "ANTHROPIC_API_KEY": key, "EVAL_SPEND": word})
		if err != nil || asked.Load() != 0 || len(files) != 0 {
			t.Errorf("%q: %v, %d requests, files %v", word, err, asked.Load(), files)
		}
		for _, part := range []string{"claude-sonnet-5-6", "$0.75", "$1.10", "$2.00", "$0.08", "SPEND=yes"} {
			if !strings.Contains(printed, part) {
				t.Errorf("%q: %q is not said: %s", word, part, printed)
			}
		}
	}
}

// The whole way with a key: the API refuses it, and it stands nowhere.
func TestARunWithAKeyKeepsItToItself(t *testing.T) {
	address, asked := api(t)
	printed, files, err := start(t, t.TempDir(), map[string]string{
		"LLM_BASE_URL": address, "ANTHROPIC_API_KEY": " " + key + "\n", "EVAL_SPEND": "yes"})
	if err == nil || asked.Load() != 1 || len(files) != 2 {
		t.Fatalf("%v, %d requests, %d files; want an error after one", err, asked.Load(), len(files))
	}
	text := printed + err.Error()
	for name, content := range files {
		if !strings.Contains(name, "claude-sonnet-5-6") {
			t.Errorf("a file is named %s", name)
		}
		text += content
	}
	if strings.Contains(text, "THEKEY") {
		t.Error("the key is in what the run left")
	}
	if !strings.Contains(text, "status 401") || !strings.Contains(text, "stopped early") {
		t.Errorf("the reason is missing: %s", text)
	}
}

func TestARunThatMayNotStart(t *testing.T) {
	address, asked := api(t)
	spent := func(dollars string) string {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "old.jsonl"), []byte(`{"at_most_usd":`+dollars+"}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	base := map[string]string{"LLM_BASE_URL": address, "ANTHROPIC_API_KEY": key, "EVAL_SPEND": "yes"}
	with := func(name, value string) map[string]string {
		env := map[string]string{name: value}
		for n, v := range base {
			if n != name {
				env[n] = v
			}
		}
		return env
	}
	for name, test := range map[string]struct {
		dir string
		env map[string]string
	}{
		"5 dollars are spent":              {spent("4.95"), base},
		"what was spent cannot be read":    {spent("x"), base},
		"no results":                       {filepath.Join(t.TempDir(), "missing"), base},
		"a model without a price":          {t.TempDir(), with("ANTHROPIC_MODEL", "claude-unknown")},
		"a key with a line break inside":   {t.TempDir(), with("ANTHROPIC_API_KEY", key+"\nX-Header: y")},
		"a model that is a key by mistake": {t.TempDir(), with("ANTHROPIC_MODEL", key)},
	} {
		_, files, err := start(t, test.dir, test.env)
		if err == nil || asked.Load() != 0 || len(files) > 1 {
			t.Errorf("%s: %v, %d requests, %d files", name, err, asked.Load(), len(files))
		}
		if err != nil && strings.Contains(err.Error(), "THEKEY") {
			t.Errorf("%s: the error shows the key", name)
		}
	}
}
