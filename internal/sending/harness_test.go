package sending_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/provider"
	"campaign-composer/internal/sending"
)

// world is the database of the app with that many people, who permit both
// channels.
type world struct {
	t     *testing.T
	owner *pgxpool.Pool
}

func newWorld(t *testing.T, people int) world {
	t.Helper()
	w := world{t, dbtest.New(t)}
	if err := db.Migrate(context.Background(), w.owner); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	w.exec(`INSERT INTO people SELECT i, 'Ayşe', 'Yılmaz', 'Van', 'p' || i || '@example.com',
		'+90' || lpad(i::text, 10, '0'), true, true, now() FROM generate_series(1, $1::int) i`, people)
	return w
}

func (w world) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.owner.Exec(context.Background(), sql, args...); err != nil {
		w.t.Fatalf("%s: %v", sql, err)
	}
}

// text is the one value of a query, as text.
func (w world) text(sql string, args ...any) string {
	w.t.Helper()
	var s string
	if err := w.owner.QueryRow(context.Background(), "SELECT coalesce(("+sql+")::text, '')", args...).Scan(&s); err != nil {
		w.t.Fatalf("%s: %v", sql, err)
	}
	return s
}

// campaign approves a campaign for the people from first to last, each message
// with a text of its own.
func (w world) campaign(first, last int, channels ...string) {
	w.t.Helper()
	var id int
	err := w.owner.QueryRow(context.Background(), "INSERT INTO campaigns (brief) VALUES ('a brief') RETURNING id").Scan(&id)
	if err != nil {
		w.t.Fatal(err)
	}
	w.exec(`INSERT INTO messages (campaign_id, person_id, channel, address, subject, body)
		SELECT $1::int, p.id, c, CASE c WHEN 'sms' THEN p.phone ELSE p.email END,
			CASE c WHEN 'sms' THEN '' ELSE 'Konu ' || $1::int || ' ' || p.id END,
			'Metin ' || $1::int || ' ' || p.id || ' ' || p.first_name
		FROM people p, unnest($4::text[]) c WHERE p.id BETWEEN $2 AND $3 ORDER BY p.id`, id, first, last, channels)
	w.exec("UPDATE campaigns SET approved_at = now() WHERE id = $1", id)
}

// states is how many messages are in each state, as "sent 2, skipped 1".
func (w world) states() string {
	w.t.Helper()
	return w.text(`SELECT string_agg(state || ' ' || n, ', ' ORDER BY state)
		FROM (SELECT state, count(*) AS n FROM messages GROUP BY state) AS s`)
}

// answered says whether an attempt has its outcome.
func (w world) answered() bool {
	w.t.Helper()
	return w.text("SELECT count(*) > 0 FROM attempts WHERE outcome IS NOT NULL") == "true"
}

// outcomes is the outcomes of the attempts in their order, "-" for none yet.
func (w world) outcomes() string {
	w.t.Helper()
	return w.text(`SELECT string_agg(coalesce(outcome, '-'), ' ' ORDER BY message_id, number) FROM attempts`)
}

// workerPool is what the process of a worker has: its rights and the settings of
// WorkerConfig. name tells its connections apart.
func (w world) workerPool(connections int32) *pgxpool.Pool {
	w.t.Helper()
	asked, err := db.WorkerConfig("postgres://campaign_worker:x@localhost/x")
	if err != nil {
		w.t.Fatal(err)
	}
	config := w.owner.Config()
	for name, value := range asked.ConnConfig.RuntimeParams {
		config.ConnConfig.RuntimeParams[name] = value
	}
	config.ConnConfig.RuntimeParams["role"] = "campaign_worker"
	config.ConnConfig.RuntimeParams["application_name"] = "sender"
	config.MaxConns = connections
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(pool.Close)
	return pool
}

// running is a Sender at work.
type running struct {
	t      *testing.T
	cancel context.CancelFunc
	done   chan struct{}
}

func start(t *testing.T, pool *pgxpool.Pool, url string, o sending.Options) running {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r := running{t, cancel, make(chan struct{})}
	s := sending.New(db.NewQueue(pool), url, o)
	go func() {
		defer close(r.done)
		s.Run(ctx)
	}()
	t.Cleanup(r.stop)
	return r
}

func (w world) send(url string) running {
	w.t.Helper()
	return start(w.t, w.workerPool(8), url, sending.Options{Timeout: 3 * time.Second})
}

func (r running) returns() {
	r.t.Helper()
	select {
	case <-r.done:
	case <-time.After(15 * time.Second):
		r.t.Error("Run did not return")
	}
}

func (r running) stop() {
	r.t.Helper()
	r.cancel()
	r.returns()
}

// until waits for condition while the sender runs.
func (r running) until(what string, condition func() bool) {
	r.t.Helper()
	for deadline := time.Now().Add(15 * time.Second); !condition(); time.Sleep(10 * time.Millisecond) {
		select {
		case <-r.done:
			r.t.Fatalf("waiting for %s: Run returned by itself", what)
		default:
		}
		if time.Now().After(deadline) {
			r.t.Fatalf("%s did not happen", what)
		}
	}
}

// arrival is a request as it reached the door of the provider.
type arrival struct {
	at                                   time.Time
	method, path, contentType, raw       string
	Key, Channel, Address, Subject, Body string
}

type door struct {
	url string
	mu  sync.Mutex
	got []arrival
}

// open serves h and notes every request when it arrives.
func open(t *testing.T, h http.Handler) *door {
	t.Helper()
	d := &door{}
	server := httptest.NewServer(d.noting(h))
	t.Cleanup(server.Close)
	d.url = server.URL
	return d
}

func (d *door) noting(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := arrival{at: time.Now(), method: r.Method, path: r.URL.Path, contentType: r.Header.Get("Content-Type")}
		raw, _ := io.ReadAll(r.Body)
		a.raw = string(raw)
		json.Unmarshal(raw, &a)
		d.mu.Lock()
		d.got = append(d.got, a)
		d.mu.Unlock()
		r.Body = io.NopCloser(bytes.NewReader(raw))
		h.ServeHTTP(w, r)
	})
}

func (d *door) arrivals() []arrival {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.got)
}

func (d *door) count() int { return len(d.arrivals()) }

// reply answers every request with status and body.
func reply(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		io.WriteString(w, body)
	}
}

var accepted = reply(200, `{"state":"accepted","id":1}`)

// first gives the first request to one handler and the others to another.
func first(one, then http.Handler) http.Handler {
	var mu sync.Mutex
	seen := false
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		h := then
		if !seen {
			h, seen = one, true
		}
		mu.Unlock()
		h.ServeHTTP(w, r)
	})
}

// mock is the real mock provider on a database of its own.
func mock(t *testing.T, choose func(provider.Message) provider.Outcome) (http.Handler, *pgxpool.Pool) {
	t.Helper()
	pool := dbtest.New(t)
	if err := provider.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrate the provider: %v", err)
	}
	return provider.New(pool, provider.Options{Choose: choose}), pool
}
