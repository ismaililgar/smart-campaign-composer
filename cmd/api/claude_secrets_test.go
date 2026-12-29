package main

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/mockllm"
)

type logBuffer struct {
	mu   sync.Mutex
	text strings.Builder
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

// briefPart is a piece of the brief that nothing but the brief itself holds.
const briefPart = "sipariş veren müşterilere"

// clean fails if an answer of our API holds the key, or the brief outside the
// fields named brief.
func clean(t *testing.T, what, body string) {
	t.Helper()
	if strings.Contains(body, "SECRETKEY") {
		t.Errorf("%s holds the key: %s", what, body)
	}
	var value any
	if json.Unmarshal([]byte(body), &value) == nil {
		var drop func(any)
		drop = func(v any) {
			switch x := v.(type) {
			case map[string]any:
				delete(x, "brief")
				for _, child := range x {
					drop(child)
				}
			case []any:
				for _, child := range x {
					drop(child)
				}
			}
		}
		drop(value)
		data, _ := json.Marshal(value)
		body = string(data)
	}
	if strings.Contains(body, briefPart) {
		t.Errorf("%s holds the brief: %s", what, body)
	}
}

// noKeyStored looks through every text and jsonb column of the public schema.
func noKeyStored(t *testing.T, observer *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	rows, err := observer.Query(ctx, `SELECT table_name, column_name FROM information_schema.columns
		WHERE table_schema = 'public' AND data_type IN ('text', 'jsonb', 'json', 'character varying', 'character', 'ARRAY')`)
	if err != nil {
		t.Fatal(err)
	}
	columns, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ Table, Column string }])
	if err != nil || len(columns) == 0 {
		t.Fatalf("%d columns: %v", len(columns), err)
	}
	for _, c := range columns {
		var n int
		err := observer.QueryRow(ctx, "SELECT count(*) FROM "+pgx.Identifier{c.Table}.Sanitize()+
			" WHERE "+pgx.Identifier{c.Column}.Sanitize()+"::text LIKE '%SECRETKEY%'").Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("the key stands in %s.%s", c.Table, c.Column)
		}
	}
}

// Row 9, through the process.
func TestLoginOfTheProcessKeepsTheKeyAndTheBriefToItself(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, getenv := environment(t)
	f := newFakeAPI(t)
	f.quote = "the key " + apiSecret + " may not ask: " + mockllm.Examples[1]

	written := &logBuffer{}
	old := log.Writer()
	log.SetOutput(written)
	// Registered before the process starts, so it runs after the process ends.
	t.Cleanup(func() { log.SetOutput(old) })

	base, stop := processOf(t, with(getenv, map[string]string{"ANTHROPIC_API_KEY": apiSecret + "\n", "LLM_BASE_URL": f.url}))
	get := func(path string) {
		t.Helper()
		_, body := request(t, "GET", base+path, "")
		clean(t, "GET "+path, body)
	}
	again := func(path, body string) {
		t.Helper()
		status, answer := request(t, "POST", base+path, body)
		clean(t, "POST "+path, answer)
		if status != 202 {
			t.Errorf("POST %s = %d %s", path, status, answer)
		}
	}
	for _, mode := range []string{"401", "529", "cut", "event"} {
		for _, segment := range []bool{true, false} {
			f.set(!segment, "")
			f.set(segment, mode)
			id := post(t, base, mockllm.Examples[1])
			path := "/api/campaigns/" + itoa(id)
			c := settled(t, base, id)
			switch {
			case segment && c.State != "failed":
				t.Errorf("%s: the segment did not fail: %s", mode, c.body)
				continue
			case !segment && (c.Content == nil || c.Content.State != "failed"):
				t.Errorf("%s: the texts did not fail: %s", mode, c.body)
				continue
			}
			clean(t, "the campaign", c.body)
			for _, p := range []string{path, path + "/content", path + "/approval", path + "/recipients",
				"/api/campaigns", "/api/llm"} {
				get(p)
			}
			// The same failure once more, by "try again".
			if segment {
				again(path+"/segment", "")
			} else {
				again(path+"/content", `{"version":`+itoa(int64(c.Version))+`}`)
			}
			clean(t, "the campaign", settled(t, base, id).body)
		}
	}
	noKeyStored(t, observer)
	if err := stop(); err != nil {
		t.Errorf("the process ended with %v", err)
	}
	text := written.String()
	if !strings.Contains(text, "listening on") {
		t.Errorf("the log of the process was not captured: %q", text)
	}
	if strings.Contains(text, "SECRETKEY") {
		t.Errorf("the log holds the key:\n%s", text)
	}
	if strings.Contains(text, briefPart) {
		t.Errorf("the log holds the brief:\n%s", text)
	}
}
