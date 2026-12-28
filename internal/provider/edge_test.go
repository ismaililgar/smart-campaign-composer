package provider_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/provider"
)

func run(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// clocked returns a provider whose database has the clock that body returns, a
// query of the table clock. A function of that name in the schema public is
// found before that of the server.
func clocked(t *testing.T, pool *pgxpool.Pool, body string) string {
	t.Helper()
	run(t, pool, `CREATE TABLE clock (ahead interval, stands_at timestamptz)`)
	run(t, pool, `INSERT INTO clock VALUES ('0', '2030-01-01')`)
	run(t, pool, `CREATE FUNCTION public.clock_timestamp() RETURNS timestamptz LANGUAGE sql VOLATILE AS $$ `+body+` $$`)
	own := reopened(t, pool, func(c *pgxpool.Config) {
		c.MaxConns = 20
		c.ConnConfig.RuntimeParams["search_path"] = "public, pg_catalog"
	})
	server := httptest.NewServer(provider.New(own, provider.Options{}))
	t.Cleanup(server.Close)
	return server.URL
}

// Row 8. Exactly one second after the 100th before it, a request is one of 101
// in a second that includes both its ends.
func TestARequestExactlyOneSecondAfterThe100thBeforeItIsRefused(t *testing.T) {
	pool := database(t)
	base := clocked(t, pool, `SELECT stands_at FROM public.clock`)
	if got := burst(t, []string{base}, of("sms", "a", 100)); got[200] != 100 {
		t.Fatalf("100 at one time: %v", got)
	}
	// Only the clock of the database is at the edge: in real time the second is
	// over.
	time.Sleep(1100 * time.Millisecond)
	run(t, pool, "UPDATE clock SET stands_at = stands_at + interval '1 second'")
	if a := send(t, base, sms("at the edge")); a.status != http.StatusTooManyRequests {
		t.Errorf("exactly 1 s later: %+v, want 429", a)
	}
	run(t, pool, "UPDATE clock SET stands_at = stands_at + interval '1 microsecond'")
	if a := send(t, base, sms("past the edge")); a.status != http.StatusOK {
		t.Errorf("1 s and 1 microsecond later: %+v, want 200", a)
	}
}
