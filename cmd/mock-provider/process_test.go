package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/seed"
)

// asProcess makes the test binary run as the provider, so that it can be killed.
const asProcess = "MOCK_PROVIDER_AS_PROCESS"

func TestMain(m *testing.M) {
	if os.Getenv(asProcess) == "" {
		os.Exit(m.Run())
	}
	err := run(context.Background(), os.Getenv, func() (net.Listener, error) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err == nil {
			fmt.Println("at", listener.Addr())
		}
		return listener, err
	})
	fmt.Println("ended:", err)
	os.Exit(1)
}

var client = &http.Client{Timeout: 20 * time.Second}

// deployment is a server with a database of the campaigns, and the settings of
// a provider that does not exist on it yet. Roles and databases belong to the
// whole server, so each test has names of its own.
type deployment struct {
	campaigns *pgxpool.Pool // the database of the app, as its owner
	name      string        // of the role and the database of the provider
	env       map[string]string
}

func deploy(t *testing.T) deployment {
	t.Helper()
	d := deployment{campaigns: dbtest.New(t), name: fmt.Sprintf("test_provider_%d", rand.Uint64())}
	address, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	address.Path = "/" + d.campaigns.Config().ConnConfig.Database
	own := *address
	own.Path = "/" + d.name
	own.User = url.UserPassword(d.name, "secret'of the provider")
	d.env = map[string]string{
		"PROVIDER_DATABASE_URL":            own.String(),
		"PROVIDER_OWNER_DATABASE_URL":      address.String(),
		"PROVIDER_TEMPORARY_ERROR_PERCENT": "0",
		"PROVIDER_PERMANENT_ERROR_PERCENT": "0",
		"PROVIDER_DELAY_PERCENT":           "0",
		"PROVIDER_DROPPED_PERCENT":         "0",
		"PROVIDER_RATE_LIMIT_PERCENT":      "0",
	}
	t.Cleanup(func() {
		ctx := context.Background()
		for _, statement := range []string{
			"DROP DATABASE IF EXISTS " + d.name + " WITH (FORCE)",
			"DROP ROLE IF EXISTS " + d.name,
		} {
			if _, err := d.campaigns.Exec(ctx, statement); err != nil {
				t.Errorf("%s: %v", statement, err)
			}
		}
	})
	return d
}

func (d deployment) getenv(name string) string { return d.env[name] }

// start runs the provider in this process and returns its address.
func (d deployment) start(t *testing.T) (base string, stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	addresses, ended := make(chan string, 1), make(chan error, 1)
	go func() {
		ended <- run(ctx, d.getenv, func() (net.Listener, error) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err == nil {
				addresses <- listener.Addr().String()
			}
			return listener, err
		})
	}()
	stop = sync.OnceFunc(func() {
		cancel()
		select {
		case err := <-ended:
			if err != nil {
				t.Errorf("stopped with %v", err)
			}
		case <-time.After(20 * time.Second):
			t.Error("the provider did not stop")
		}
	})
	select {
	case address := <-addresses:
		t.Cleanup(stop)
		return "http://" + address, stop
	case err := <-ended:
		t.Fatalf("the provider ended: %v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("the provider does not listen")
	}
	return "", nil
}

// spawn runs the provider as a process of its own.
func (d deployment) spawn(t *testing.T) (base string, kill func()) {
	t.Helper()
	command := exec.Command(os.Args[0])
	command.Env = []string{asProcess + "=1"}
	for name, value := range d.env {
		command.Env = append(command.Env, name+"="+value)
	}
	out, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	kill = sync.OnceFunc(func() {
		command.Process.Kill()
		command.Wait()
	})
	t.Cleanup(kill)
	line, err := bufio.NewReader(out).ReadString('\n')
	address, ok := strings.CutPrefix(strings.TrimSpace(line), "at ")
	if !ok {
		t.Fatalf("the process said %q %v", line, err)
	}
	go io.Copy(io.Discard, out)
	return "http://" + address, kill
}

func request(t *testing.T, method, address, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, address, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, address, err)
	}
	defer response.Body.Close()
	read, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, strings.TrimSpace(string(read))
}

func message(key string) string {
	return fmt.Sprintf(`{"key":%q,"channel":"sms","address":"+905550000001","body":"Merhaba"}`, key)
}

// accepted sends the message of key and returns the answer of its acceptance.
func accepted(t *testing.T, base, key string) string {
	t.Helper()
	status, body := request(t, "POST", base+"/messages", message(key))
	var a struct{ State string }
	if status != 200 || json.Unmarshal([]byte(body), &a) != nil || a.State != "accepted" {
		t.Fatalf("send %s: %d %s", key, status, body)
	}
	return body
}

// Row 17: an empty server, a second start, and no endpoint but its own.
func TestTheProviderMakesItsDatabaseAndKeepsItAtTheNextStart(t *testing.T) {
	t.Parallel()
	d := deploy(t)
	base, stop := d.start(t)
	for _, path := range []string{"/healthz", "/readyz"} {
		if status, body := request(t, "GET", base+path, ""); status != 200 {
			t.Errorf("%s: %d %s", path, status, body)
		}
	}
	first := accepted(t, base, "k")
	for _, other := range []string{
		"DELETE /messages/k", "DELETE /messages", "PUT /messages/k", "POST /messages/k", "GET /messages",
		"GET /requests", "DELETE /requests", "POST /reset", "POST /outcome", "GET /",
	} {
		method, path, _ := strings.Cut(other, " ")
		if status, _ := request(t, method, base+path, ""); status != 404 && status != 405 {
			t.Errorf("%s: %d, want no endpoint", other, status)
		}
	}
	stop()

	base, _ = d.start(t)
	if again := accepted(t, base, "k"); again != first {
		t.Errorf("after the second start %s, first %s", again, first)
	}
}

// Row 17: the server that already has the campaign data.
func TestTheProviderStartsBesideTheCampaignData(t *testing.T) {
	t.Parallel()
	d := deploy(t)
	ctx := context.Background()
	if err := db.Setup(ctx, d.campaigns, seed.Today(time.Now())); err != nil {
		t.Fatal(err)
	}
	base, _ := d.start(t)
	accepted(t, base, "k")
	var people, tables int
	err := d.campaigns.QueryRow(ctx, `SELECT (SELECT count(*) FROM people),
		(SELECT count(*) FROM pg_tables WHERE tablename IN ('requests', 'channels'))`).Scan(&people, &tables)
	if err != nil || people != 5000 || tables != 0 {
		t.Errorf("%d people, %d tables of the provider in the database of the app: %v", people, tables, err)
	}
}

// Row 17.
func TestTwoStartsAtOnceBothComeUp(t *testing.T) {
	t.Parallel()
	d := deploy(t)
	var bases [2]string
	var wg sync.WaitGroup
	for i := range bases {
		wg.Go(func() { bases[i], _ = d.start(t) })
	}
	wg.Wait()
	if t.Failed() || bases[0] == "" || bases[1] == "" {
		t.Fatal("both must come up")
	}
	if first, again := accepted(t, bases[0], "k"), accepted(t, bases[1], "k"); first != again {
		t.Errorf("two answers for one key: %s and %s", first, again)
	}
}

// Row 4: the process is killed and started again.
func TestAKilledProviderRemembersItsKeys(t *testing.T) {
	t.Parallel()
	d := deploy(t)
	base, kill := d.spawn(t)
	first := accepted(t, base, "k")
	kill()
	base, _ = d.spawn(t)
	if again := accepted(t, base, "k"); again != first {
		t.Errorf("after the kill %s, first %s", again, first)
	}
}

// Row 16: the settings reach the running provider.
func TestTheSettingsDecideWhatTheProviderDoes(t *testing.T) {
	t.Parallel()
	d := deploy(t)
	d.env["PROVIDER_PERMANENT_ERROR_PERCENT"] = "100"
	base, stop := d.start(t)
	if status, body := request(t, "POST", base+"/messages", message("refused")); status != 422 {
		t.Errorf("permanent at 100: %d %s", status, body)
	}
	stop()

	d.env["PROVIDER_PERMANENT_ERROR_PERCENT"] = "0"
	d.env["PROVIDER_DELAY_PERCENT"], d.env["PROVIDER_DELAY"] = "100", "700ms"
	base, _ = d.start(t)
	start := time.Now()
	accepted(t, base, "late")
	if took := time.Since(start); took < 700*time.Millisecond || took > 1900*time.Millisecond {
		t.Errorf("answered after %v, want the set delay", took)
	}
}

// Rows 16, 17: the provider does not start with unusable settings. It would
// otherwise change the password of the owner or of the app, or shut the app out
// of its database.
func TestUnusableSettingsStopTheStart(t *testing.T) {
	t.Parallel()
	d := deploy(t)
	owner, err := url.Parse(d.env["PROVIDER_OWNER_DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	own, err := url.Parse(d.env["PROVIDER_DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	with := func(change func(*url.URL)) string {
		changed := *own
		change(&changed)
		return changed.String()
	}
	for _, c := range []struct{ name, variable, value string }{
		{"no own URL", "PROVIDER_DATABASE_URL", ""},
		{"no owner URL", "PROVIDER_OWNER_DATABASE_URL", ""},
		{"not a URL", "PROVIDER_DATABASE_URL", "postgres://x:secret@[?"},
		{"not a URL of the owner", "PROVIDER_OWNER_DATABASE_URL", "postgres://x:secret@[?"},
		{"the role of the owner", "PROVIDER_DATABASE_URL", with(func(u *url.URL) {
			u.User = url.UserPassword(owner.User.Username(), "secret")
		})},
		{"the role of the app", "PROVIDER_DATABASE_URL", with(func(u *url.URL) {
			u.User = url.UserPassword("campaign_app", "secret")
		})},
		{"the database of the app", "PROVIDER_DATABASE_URL", with(func(u *url.URL) { u.Path = owner.Path })},
		{"a rate", "PROVIDER_DROPPED_PERCENT", "101"},
	} {
		env := map[string]string{}
		for name, value := range d.env {
			env[name] = value
		}
		env[c.variable] = c.value
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		listened := false
		err := run(ctx, func(name string) string { return env[name] }, func() (net.Listener, error) {
			listened = true
			cancel()
			return net.Listen("tcp", "127.0.0.1:0")
		})
		cancel()
		if err == nil || listened || !strings.HasPrefix(err.Error(), c.variable) {
			t.Errorf("%s: listened %v, error %v", c.name, listened, err)
			continue
		}
		if strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: the error shows a password: %v", c.name, err)
		}
	}
}

// Row 18. The name starts with TestLogin because it sets the password of the
// role of the app.
func TestLoginAcrossTheTwoDatabasesIsShut(t *testing.T) {
	dbtest.LockAppRole(t)
	d := deploy(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, d.campaigns); err != nil {
		t.Fatal(err)
	}
	if err := db.SetAppPassword(ctx, d.campaigns, "password-of-the-app"); err != nil {
		t.Fatal(err)
	}
	base, _ := d.start(t)
	accepted(t, base, "k")

	connect := func(user, password, database string) (*pgx.Conn, error) {
		address, err := url.Parse(d.env["PROVIDER_OWNER_DATABASE_URL"])
		if err != nil {
			t.Fatal(err)
		}
		address.User, address.Path = url.UserPassword(user, password), "/"+database
		conn, err := pgx.Connect(ctx, address.String())
		if err == nil {
			t.Cleanup(func() { conn.Close(ctx) })
		}
		return conn, err
	}
	campaigns := d.campaigns.Config().ConnConfig.Database
	if _, err := connect("campaign_app", "password-of-the-app", campaigns); err != nil {
		t.Fatalf("the app cannot reach its own database: %v", err)
	}
	if _, err := connect("campaign_app", "password-of-the-app", d.name); err == nil ||
		!strings.Contains(err.Error(), "permission denied for database") {
		t.Errorf("the app in the database of the provider: %v", err)
	}

	conn, err := connect(d.name, "secret'of the provider", campaigns)
	if err != nil {
		return // not being let in is as good
	}
	rows, err := d.campaigns.Query(ctx, "SELECT tablename FROM pg_tables WHERE schemaname = 'public'")
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(tables) < 5 {
		t.Fatalf("tables %v %v", tables, err)
	}
	for _, table := range tables {
		if _, err := conn.Exec(ctx, "SELECT FROM "+table); err == nil ||
			!strings.Contains(err.Error(), "permission denied") {
			t.Errorf("the provider reads %s: %v", table, err)
		}
	}
}
