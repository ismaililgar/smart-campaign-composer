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

// Row 8. A second after the 100th before it was committed, by the clock of the
// machine, a request passes, and not before: the clock of the database stands.
func TestARequestExactlyOneSecondAfterThe100thBeforeItIsRefused(t *testing.T) {
	pool := database(t)
	base := clocked(t, pool, `SELECT stands_at FROM public.clock`)
	run(t, pool, "ALTER DATABASE "+pool.Config().ConnConfig.Database+" SET search_path = public, pg_catalog")
	if got := burst(t, []string{base}, of("sms", "a", 100)); got[200] != 100 {
		t.Fatalf("100 at one time: %v", got)
	}
	// asked says what a provider without a memory of its own answers when the 100
	// settled the given time ago, and how long after their settling it did.
	asked := func(key string, ago time.Duration) (answer, time.Duration) {
		t.Helper()
		fresh := serving(t, pool, provider.Options{})
		settled := sinceBoot(t) - ago
		run(t, pool, "UPDATE requests SET settled = $1 WHERE passed", settled.Nanoseconds())
		a := send(t, fresh, sms(key))
		return a, sinceBoot(t) - settled
	}
	for try := 1; ; try++ {
		a, after := asked("before the edge "+count(try), 900*time.Millisecond)
		if after < time.Second {
			if a.status != http.StatusTooManyRequests {
				t.Errorf("%v after the 100th settled: %+v, want 429", after, a)
			}
			break
		}
		if try == attempts {
			t.Fatalf("asked too late to tell, %d times", attempts)
		}
	}
	if a, after := asked("past the edge", 1100*time.Millisecond); a.status != http.StatusOK {
		t.Errorf("%v after the 100th settled: %+v, want 200", after, a)
	}
}
