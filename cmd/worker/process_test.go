package main

// The process of a worker, run as main.go runs it, so that it can be signalled
// and killed. The provider is the real mock, in the process of the test.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/provider"
)

// asProcess makes the test binary run as the worker.
const asProcess = "WORKER_AS_PROCESS"

// workerPassword is the one every test of this package gives campaign_worker, so
// that they can run at the same time under dbtest.ShareAppRole.
const workerPassword = "password-of-the-worker"

func TestMain(m *testing.M) {
	if os.Getenv(asProcess) == "" {
		os.Exit(m.Run())
	}
	main()
	os.Exit(0)
}

func TestUnusableSettingsStopTheWorker(t *testing.T) {
	t.Parallel()
	const database = "postgres://campaign_worker:s3cret@127.0.0.1:1/campaign?sslmode=disable"
	const providerURL = "http://127.0.0.1:1"
	for name, c := range map[string]struct{ database, provider, variable string }{
		"no database":        {"", providerURL, "DATABASE_URL"},
		"the app":            {strings.Replace(database, "campaign_worker", "campaign_app", 1), providerURL, "DATABASE_URL"},
		"the owner":          {strings.Replace(database, "campaign_worker", "postgres", 1), providerURL, "DATABASE_URL"},
		"not a database URL": {"s3cret", providerURL, "DATABASE_URL"},
		"no provider":        {database, "", "PROVIDER_URL"},
		"no scheme":          {database, "mock-provider:8080", "PROVIDER_URL"},
		"a path only":        {database, "/messages", "PROVIDER_URL"},
		"no host":            {database, "http://", "PROVIDER_URL"},
		"another scheme":     {database, "ftp://user:s3cret@provider", "PROVIDER_URL"},
		"unreadable":         {database, "http://user:s3cret@[?", "PROVIDER_URL"},
		"http":               {database, providerURL, ""},
		"https with a port":  {database, "https://provider.example:8443", ""},
	} {
		env := map[string]string{"DATABASE_URL": c.database, "PROVIDER_URL": c.provider}
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		err := run(ctx, func(name string) string { return env[name] })
		cancel()
		switch {
		case c.variable == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.variable != "" && (err == nil || !strings.HasPrefix(err.Error(), c.variable)):
			t.Errorf("%s: error %v, want one that starts with %s", name, err, c.variable)
		case err != nil && strings.Contains(err.Error(), "s3cret"):
			t.Errorf("%s: the error shows a password: %v", name, err)
		}
	}
}

// deployment is a database with an approved campaign and the provider.
type deployment struct {
	t         *testing.T
	owner     *pgxpool.Pool
	records   *pgxpool.Pool // of the provider
	env       []string
	messages  int
	processes []*process

	mu       sync.Mutex
	requests int
	gate     chan struct{} // nil: nothing is held
	stored   bool          // held after the provider stored the message, not before
	handler  http.Handler
}

// deploy approves a campaign for that many people, on both channels. The
// provider does not listen until listen is called.
func deploy(t *testing.T, people int) *deployment {
	t.Helper()
	dbtest.ShareAppRole(t) // first: released after everything else
	ctx := context.Background()
	d := &deployment{t: t, owner: dbtest.New(t), records: dbtest.New(t), messages: 2 * people}
	if err := db.Migrate(ctx, d.owner); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := provider.Migrate(ctx, d.records); err != nil {
		t.Fatalf("migrate the provider: %v", err)
	}
	d.handler = provider.New(d.records, provider.Options{})
	for _, statement := range []string{
		fmt.Sprintf(`INSERT INTO people SELECT i, 'Ayşe', 'Yılmaz', 'Van', 'p' || i || '@example.com',
			'+90' || lpad(i::text, 10, '0'), true, true, now() FROM generate_series(1, %d) i`, people),
		"INSERT INTO campaigns (brief) VALUES ('a brief')",
		`INSERT INTO messages (campaign_id, person_id, channel, address, subject, body)
			SELECT c.id, p.id, ch, CASE ch WHEN 'sms' THEN p.phone ELSE p.email END,
				CASE ch WHEN 'sms' THEN '' ELSE 'Konu' END, 'Metin ' || p.id
			FROM campaigns c, people p, unnest(array['sms', 'email']) ch ORDER BY p.id`,
		"UPDATE campaigns SET approved_at = now()",
	} {
		d.exec(statement)
	}
	if err := db.SetWorkerPassword(ctx, d.owner, workerPassword); err != nil {
		t.Fatalf("password of the worker: %v", err)
	}
	address, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	address.User = url.UserPassword("campaign_worker", workerPassword)
	address.Path = "/" + d.database()
	d.env = []string{asProcess + "=1", "DATABASE_URL=" + address.String()}
	return d
}

func (d *deployment) database() string { return d.owner.Config().ConnConfig.Database }

func (d *deployment) exec(sql string) {
	d.t.Helper()
	if _, err := d.owner.Exec(context.Background(), sql); err != nil {
		d.t.Fatalf("%s: %v", sql, err)
	}
}

func number(t *testing.T, pool *pgxpool.Pool, sql string) (n int) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func (d *deployment) count(sql string) int { d.t.Helper(); return number(d.t, d.owner, sql) }

func (d *deployment) sent() int {
	d.t.Helper()
	return d.count("SELECT count(*) FROM messages WHERE state = 'sent'")
}

func (d *deployment) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(body))
	d.mu.Lock()
	d.requests++
	gate, stored := d.gate, d.stored
	d.mu.Unlock()
	if gate == nil {
		d.handler.ServeHTTP(w, r)
		return
	}
	if !stored {
		<-gate
		d.handler.ServeHTTP(w, r)
		return
	}
	answer := httptest.NewRecorder()
	d.handler.ServeHTTP(answer, r)
	<-gate
	w.WriteHeader(answer.Code)
	w.Write(answer.Body.Bytes())
}

func (d *deployment) asked() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.requests
}

// listen starts the provider at address, "127.0.0.1:0" for any.
func (d *deployment) listen(address string) {
	d.t.Helper()
	listener, err := net.Listen("tcp", address)
	if err != nil {
		d.t.Fatal(err)
	}
	server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: d}}
	server.Start()
	d.t.Cleanup(server.Close)
	d.env = append(d.env, "PROVIDER_URL="+server.URL)
}

// hold makes the provider keep every answer until the returned function is
// called.
func (d *deployment) hold(stored bool) (release func()) {
	gate := make(chan struct{})
	d.mu.Lock()
	d.gate, d.stored = gate, stored
	d.mu.Unlock()
	release = sync.OnceFunc(func() {
		d.mu.Lock()
		d.gate = nil
		d.mu.Unlock()
		close(gate)
	})
	d.t.Cleanup(release)
	return release
}

// output is what a process wrote.
type output struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.text.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.text.String()
}

type process struct {
	command *exec.Cmd
	out     output
	ended   chan struct{}
	gone    bool // it was told to end
}

func (d *deployment) spawn() *process {
	d.t.Helper()
	p := &process{command: exec.Command(os.Args[0]), ended: make(chan struct{})}
	p.command.Env = d.env
	p.command.Stdout, p.command.Stderr = &p.out, &p.out
	if err := p.command.Start(); err != nil {
		d.t.Fatal(err)
	}
	go func() {
		p.command.Wait()
		close(p.ended)
	}()
	d.t.Cleanup(p.kill)
	d.processes = append(d.processes, p)
	return p
}

func (p *process) kill() {
	p.gone = true
	p.command.Process.Kill()
	<-p.ended
}

// terminate sends SIGTERM and wants exit code 0 within the time.
func (p *process) terminate(t *testing.T, within time.Duration) {
	t.Helper()
	p.gone = true
	p.command.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.ended:
		if code := p.command.ProcessState.ExitCode(); code != 0 {
			t.Errorf("exit code %d: %s", code, p.out.String())
		}
	case <-time.After(within):
		t.Errorf("still running %s after SIGTERM: %s", within, p.out.String())
	}
}

// until waits for condition. A worker that ends by itself fails the test.
func (d *deployment) until(what string, condition func() bool) {
	d.t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !condition(); time.Sleep(20 * time.Millisecond) {
		for _, p := range d.processes {
			select {
			case <-p.ended:
				if !p.gone {
					d.t.Fatalf("waiting for %s: a worker ended by itself: %v %s", what, p.command.ProcessState, p.out.String())
				}
			default:
			}
		}
		if time.Now().After(deadline) {
			d.t.Fatalf("%s did not happen; %d of %d sent, %d requests", what, d.sent(), d.messages, d.asked())
		}
	}
}

// expire ends the leases, instead of 60 s of waiting.
func (d *deployment) expire() {
	d.t.Helper()
	d.exec("UPDATE messages SET next_at = now() WHERE state = 'sending'")
}

// allSent waits for every message. A lease of 3 s whose attempt has no result,
// or an unknown one, is ended: nobody may be left to hold it.
func (d *deployment) allSent() {
	d.t.Helper()
	d.until("all sent", func() bool {
		d.exec(`UPDATE messages m SET next_at = now() WHERE state = 'sending' AND EXISTS (SELECT FROM attempts a
			WHERE a.message_id = m.id AND a.number = m.attempt AND a.leased_at < now() - interval '3 seconds'
				AND a.outcome IS DISTINCT FROM 'accepted')`)
		return d.sent() == d.messages
	})
}

func (d *deployment) deliveredOnce() {
	d.t.Helper()
	all := number(d.t, d.records, "SELECT count(*) FROM messages WHERE state = 'accepted'")
	people := number(d.t, d.records, "SELECT count(DISTINCT (channel, address)) FROM messages")
	if all != d.messages || people != d.messages {
		d.t.Errorf("%d deliveries to %d addresses, want %d each", all, people, d.messages)
	}
}

// Row 18. The names start with TestLogin because the workers log in.
func TestLoginOfTheOtherWorkerAfterOneIsKilled(t *testing.T) {
	for name, moment := range map[string]string{
		"before the request":                     "slot",
		"while the provider holds the request":   "request",
		"after the provider stored, not written": "stored",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := deploy(t, 3)
			d.listen("127.0.0.1:0")
			release := func() {}
			if moment == "slot" {
				tx, err := d.owner.Begin(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				release = sync.OnceFunc(func() { tx.Rollback(context.Background()) })
				t.Cleanup(release)
				if _, err := tx.Exec(context.Background(), "SELECT FROM send_slots FOR UPDATE"); err != nil {
					t.Fatal(err)
				}
			} else {
				release = d.hold(moment == "stored")
			}
			first := d.spawn()
			d.until("the first worker holds all", func() bool {
				if moment == "slot" {
					return d.count("SELECT count(*) FROM messages WHERE state = 'sending'") == d.messages
				}
				return d.asked() == d.messages &&
					(moment != "stored" || number(t, d.records, "SELECT count(*) FROM messages") == d.messages)
			})
			d.spawn()
			first.kill()
			if moment == "slot" && d.asked() != 0 {
				t.Fatalf("%d requests while waiting for a slot", d.asked())
			}
			release()
			d.expire()
			d.until("all sent", func() bool { return d.sent() == d.messages })
			d.deliveredOnce()
		})
	}
}

// Row 22.
func TestLoginOfAWorkerThatIsToldToStop(t *testing.T) {
	t.Parallel()
	d := deploy(t, 40)
	d.listen("127.0.0.1:0")
	release := d.hold(false)
	p := d.spawn()
	d.until("requests", func() bool { return d.asked() >= 20 })
	p.gone = true
	p.command.Process.Signal(syscall.SIGTERM)
	time.Sleep(100 * time.Millisecond) // two signals at once would arrive as one
	p.command.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.ended:
		t.Fatalf("ended while its requests wait: %s", p.out.String())
	case <-time.After(500 * time.Millisecond):
	}
	release()
	p.terminate(t, 20*time.Second)
	if open := d.count("SELECT count(*) FROM attempts WHERE outcome IS NULL"); open != 0 {
		t.Errorf("%d attempts without a result", open)
	}
	if sent, asked := d.sent(), d.asked(); sent != asked || sent == d.messages {
		t.Errorf("%d sent of %d requests of %d messages; want what it held, not all", sent, asked, d.messages)
	}

	// Idle: connected, nothing due.
	d.exec("UPDATE messages SET next_at = now() + interval '50 seconds' WHERE state = 'queued'")
	d.until("the connections of the first worker gone", func() bool { // or they pass for those of the idle one
		return d.count(`SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND usename = 'campaign_worker'`) == 0
	})
	idle := d.spawn()
	d.until("the idle worker", func() bool {
		return d.count(`SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND usename = 'campaign_worker'`) > 0
	})
	idle.terminate(t, 5*time.Second)
}

// allow lets the database take new connections or refuse them, from outside it.
func (d *deployment) allow(connections bool) {
	d.t.Helper()
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		d.t.Fatal(err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, fmt.Sprintf("ALTER DATABASE %s ALLOW_CONNECTIONS %t", d.database(), connections)); err != nil {
		d.t.Fatal(err)
	}
}

// Row 19.
func TestLoginOfWorkersWhoseDatabaseGoesAway(t *testing.T) {
	t.Parallel()
	d := deploy(t, 150)
	d.listen("127.0.0.1:0")
	// Connections of the test that are there before the database refuses new ones.
	owner, err := d.owner.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Release()
	d.spawn()
	d.spawn()
	d.until("sending", func() bool { return d.asked() >= 20 })

	d.allow(false)
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		_, err := owner.Exec(context.Background(), `SELECT pg_terminate_backend(pid) FROM pg_stat_activity
			WHERE datname = current_database() AND usename = 'campaign_worker'`)
		if err != nil {
			t.Fatal(err)
		}
	}
	d.allow(true)

	d.allSent()
	d.deliveredOnce()
}

// Row 19: started before the database can be reached and the provider listens.
func TestLoginOfAWorkerStartedBeforeTheOthers(t *testing.T) {
	t.Parallel()
	d := deploy(t, 2)
	reserved, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := reserved.Addr().String()
	reserved.Close()
	d.env = append(d.env, "PROVIDER_URL=http://"+address)
	owner, err := d.owner.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	owner.Release()
	d.allow(false)
	p := d.spawn()
	// It says that it cannot reach the database, and stays.
	d.until("a complaint", func() bool { return strings.Contains(p.out.String(), "not currently accepting connections") })
	d.allow(true)
	d.until("an attempt nobody took", func() bool {
		return d.count("SELECT count(*) FROM attempts WHERE outcome = 'unknown'") > 0
	})
	d.listen(address)
	d.allSent()
	d.deliveredOnce()
	p.terminate(t, 20*time.Second)
}

// proxy stands between a worker and the database. Once silent, its connections,
// new ones too, stay open and nothing is passed on in either direction.
type proxy struct {
	address string
	silent  atomic.Bool
	mu      sync.Mutex
	open    []net.Conn
}

// newProxy starts a proxy to target and returns it; close ends its connections.
func newProxy(t *testing.T, target string) *proxy {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &proxy{address: listener.Addr().String()}
	t.Cleanup(func() {
		listener.Close()
		p.close()
	})
	keep := func(c net.Conn) {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.open = append(p.open, c)
	}
	pipe := func(to, from net.Conn) {
		defer to.Close()
		buffer := make([]byte, 32<<10)
		for {
			n, err := from.Read(buffer)
			if n > 0 && !p.silent.Load() {
				to.Write(buffer[:n])
			}
			if err != nil {
				return
			}
		}
	}
	go func() {
		for {
			worker, err := listener.Accept()
			if err != nil {
				return
			}
			keep(worker)
			database, err := net.Dial("tcp", target)
			if err != nil {
				worker.Close()
				continue
			}
			keep(database)
			go pipe(database, worker)
			go pipe(worker, database)
		}
	}()
	return p
}

func (p *proxy) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.open {
		c.Close()
	}
}

// spawnBehind starts a worker that reaches the database through a proxy.
func (d *deployment) spawnBehind() (*process, *proxy) {
	d.t.Helper()
	address, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		d.t.Fatal(err)
	}
	between := newProxy(d.t, address.Host)
	address.Host = between.address
	address.User = url.UserPassword("campaign_worker", workerPassword)
	address.Path = "/" + d.database()
	saved := d.env
	d.env = append(slices.Clip(saved), "DATABASE_URL="+address.String()) // the last one counts
	p := d.spawn()
	d.env = saved
	return p, between
}

// lockSlots makes every worker wait before its requests, until release.
func (d *deployment) lockSlots() (release func()) {
	d.t.Helper()
	tx, err := d.owner.Begin(context.Background())
	if err != nil {
		d.t.Fatal(err)
	}
	release = sync.OnceFunc(func() { tx.Rollback(context.Background()) })
	d.t.Cleanup(release)
	if _, err := tx.Exec(context.Background(), "SELECT FROM send_slots FOR UPDATE"); err != nil {
		d.t.Fatal(err)
	}
	return release
}

// Row 22: a stop ends in time, also when what is held cannot be finished. The
// time is that which compose gives before it kills.
func TestLoginOfAWorkerThatIsToldToStopWhileTheDatabaseFails(t *testing.T) {
	t.Parallel()
	const within = 20 * time.Second
	held := func(d *deployment) bool {
		return d.count("SELECT count(*) FROM messages WHERE state = 'sending'") == d.messages
	}
	// Each stops the worker that holds the messages, then repairs the database.
	for name, stop := range map[string]func(t *testing.T, d *deployment){
		"every slot fails": func(t *testing.T, d *deployment) {
			d.exec(`CREATE FUNCTION broken() RETURNS trigger LANGUAGE plpgsql
				AS $$ BEGIN RAISE EXCEPTION 'broken'; END $$`)
			d.exec("CREATE TRIGGER broken BEFORE UPDATE ON send_slots FOR EACH ROW EXECUTE FUNCTION broken()")
			p := d.spawn()
			d.until("the worker holds all", func() bool { return held(d) })
			p.terminate(t, within)
			d.exec("DROP TRIGGER broken ON send_slots")
		},
		"the database goes silent": func(t *testing.T, d *deployment) {
			release := d.lockSlots()
			p, between := d.spawnBehind()
			d.until("the worker holds all", func() bool { return held(d) })
			between.silent.Store(true)
			release()
			p.terminate(t, within)
			between.close()
		},
		"the database goes silent before the result": func(t *testing.T, d *deployment) {
			answer := d.hold(true)
			p, between := d.spawnBehind()
			d.until("the provider has all", func() bool {
				return d.asked() == d.messages &&
					number(t, d.records, "SELECT count(*) FROM messages") == d.messages
			})
			between.silent.Store(true)
			time.AfterFunc(500*time.Millisecond, answer) // after the signal
			p.terminate(t, within)
			between.close()
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := deploy(t, 10) // as many per channel as a worker takes at once
			d.listen("127.0.0.1:0")
			stop(t, d)
			if t.Failed() {
				return
			}
			d.spawn()
			d.expire()
			d.until("all sent", func() bool { return d.sent() == d.messages })
			d.deliveredOnce()
		})
	}
}
