package chaos

// The processes, what the marketer does over HTTP, and what happens to the data.

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/mockllm"
)

// build builds the three commands once. api and mock-provider listen on the
// fixed port 8080, which one machine has once: only that address is replaced,
// with an overlay of the build. Everything else is the code as it is.
func build(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	replace := map[string]string{}
	for _, command := range []string{"api", "mock-provider"} {
		main := filepath.Join(root, "cmd", command, "main.go")
		source, err := os.ReadFile(main)
		if err != nil {
			t.Fatal(err)
		}
		const fixed = `net.Listen("tcp", ":8080")`
		if strings.Count(string(source), fixed) != 1 {
			t.Fatalf("%s does not listen as expected", main)
		}
		replace[main] = filepath.Join(dir, command+".go")
		changed := strings.Replace(string(source), fixed, `net.Listen("tcp", "127.0.0.1:0")`, 1)
		if err := os.WriteFile(replace[main], []byte(changed), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	overlay, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(file, overlay, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"api", "mock-provider", "worker"} {
		c := exec.Command("go", "build", "-overlay", file, "-o", filepath.Join(dir, command), "./cmd/"+command)
		c.Dir = root
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", command, err, out)
		}
	}
	return dir
}

type process struct {
	command *exec.Cmd
	ended   chan struct{}
	address chan string
	killed  bool

	mu    sync.Mutex
	lines []string
}

func (p *process) Write(line []byte) (int, error) { return len(line), nil }

func (p *process) kill() {
	p.killed = true
	p.command.Process.Kill() // SIGKILL
	<-p.ended
}

func (p *process) hasEnded() bool {
	select {
	case <-p.ended:
		return true
	default:
		return false
	}
}

func (p *process) tail() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return strings.Join(p.lines[max(len(p.lines)-20, 0):], "\n")
}

type system struct {
	t         *testing.T
	r         *rand.Rand
	binaries  string
	pool      *pgxpool.Pool // the owner of the database of the campaigns
	records   *pgxpool.Pool // the database of the provider
	times     *pgxpool.Pool // pool, with the clock of the api and the workers
	api       string
	databases url.URL
	proxy     *proxy
	workers   [3]*process
	processes []*process

	keys      map[string]message // by idempotency key, of all messages
	withdrawn []withdrawal
	stopped   time.Time // when the stop was answered
	cancelled map[string]bool
	killedAt  time.Time // by the clock of the waits
	killed    time.Time // by the clock that does not jump
	died      time.Time
	orphans   int // messages the killed worker held
	jumps     int // of the clock
	finished  chan struct{}
	passing   sync.WaitGroup
}

func (s *system) spawn(name string, env ...string) *process {
	s.t.Helper()
	p := &process{command: exec.Command(filepath.Join(s.binaries, name)),
		ended: make(chan struct{}), address: make(chan string, 1)}
	p.command.Env = env
	out, err := p.command.StderrPipe()
	if err != nil {
		s.t.Fatal(err)
	}
	if err := p.command.Start(); err != nil {
		s.t.Fatal(err)
	}
	go func() {
		for lines := bufio.NewScanner(out); lines.Scan(); {
			p.mu.Lock()
			p.lines = append(p.lines, lines.Text())
			p.mu.Unlock()
			if _, address, found := strings.Cut(lines.Text(), "listening on "); found {
				p.address <- address
			}
		}
		p.command.Wait()
		close(p.ended)
	}()
	s.t.Cleanup(p.kill)
	s.processes = append(s.processes, p)
	return p
}

// listening returns the address a server says it listens on.
func (s *system) listening(p *process) string {
	s.t.Helper()
	select {
	case address := <-p.address:
		return "http://127.0.0.1" + address[strings.LastIndex(address, ":"):]
	case <-p.ended:
	case <-time.After(60 * time.Second):
	}
	s.t.Fatalf("a server does not listen: %s", p.tail())
	return ""
}

func (s *system) database(user, password, name string) string {
	address := s.databases
	if user != "" {
		address.User = url.UserPassword(user, password)
	}
	address.Path = "/" + name
	return address.String()
}

// onMovedClock is address for a process whose clock the test can jump.
func onMovedClock(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		panic(err)
	}
	q := u.Query()
	q.Set("search_path", movedPath)
	u.RawQuery = q.Encode()
	return u.String()
}

// movedPath puts the functions of the schema moved before those of PostgreSQL.
const movedPath = "moved,pg_catalog,public"

// jumpable makes a clock of the database that jump moves, for the sessions with
// movedPath: the api, the workers and s.times. The provider keeps its own.
func (s *system) jumpable() {
	s.t.Helper()
	ctx := context.Background()
	if _, err := s.pool.Exec(ctx, `CREATE SCHEMA moved;
		CREATE TABLE moved.ahead (by interval);
		INSERT INTO moved.ahead VALUES ('0');
		CREATE FUNCTION moved.clock_timestamp() RETURNS timestamptz LANGUAGE sql VOLATILE
			AS 'SELECT pg_catalog.clock_timestamp() + (SELECT by FROM moved.ahead)';
		CREATE FUNCTION moved.now() RETURNS timestamptz LANGUAGE sql STABLE
			AS 'SELECT pg_catalog.now() + (SELECT by FROM moved.ahead)';
		GRANT USAGE ON SCHEMA moved TO PUBLIC;
		GRANT SELECT ON moved.ahead TO PUBLIC`); err != nil {
		s.t.Fatal(err)
	}
	config := s.pool.Config().Copy()
	config.ConnConfig.RuntimeParams["search_path"] = movedPath
	var err error
	if s.times, err = pgxpool.NewWithConfig(ctx, config); err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(s.times.Close)
}

// jump sets the clock forward or back, on top of earlier jumps.
func (s *system) jump(by time.Duration) {
	s.t.Helper()
	if _, err := s.pool.Exec(context.Background(), "UPDATE moved.ahead SET by = by + $1::interval", by); err != nil {
		s.t.Fatal(err)
	}
	s.jumps++
	s.t.Logf("the clock of the database jumps by %s", by)
}

// watch notes what the rules cannot read at the end: when each attempt was
// leased, by the clock that does not jump, and every late place that is freed
// before its time.
func (s *system) watch() {
	s.t.Helper()
	if _, err := s.pool.Exec(context.Background(), `
		CREATE TABLE leased (message_id bigint, number int, at timestamptz);
		CREATE FUNCTION note_leased() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
		BEGIN INSERT INTO leased VALUES (NEW.message_id, NEW.number, clock_timestamp()); RETURN NULL; END $$;
		CREATE TRIGGER note_leased AFTER INSERT ON attempts FOR EACH ROW EXECUTE FUNCTION note_leased();
		CREATE TABLE freed_early (message_id bigint);
		CREATE FUNCTION note_freed() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
		BEGIN INSERT INTO freed_early VALUES (OLD.message_id); RETURN NULL; END $$;
		CREATE TRIGGER note_freed AFTER UPDATE ON send_places FOR EACH ROW
			WHEN (OLD.late_until > steady_now() AND NEW.late_until = '-infinity') EXECUTE FUNCTION note_freed()`); err != nil {
		s.t.Fatal(err)
	}
}

// start starts the provider, the api and the network between workers and
// provider, on databases of their own.
func start(t *testing.T, binaries string, r *rand.Rand) *system {
	t.Helper()
	dbtest.ShareAppRole(t) // first: released after everything else
	ctx := context.Background()
	s := &system{t: t, r: r, binaries: binaries, pool: dbtest.New(t), cancelled: map[string]bool{},
		finished: make(chan struct{})}
	address, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	s.databases = *address
	owner := s.database("", "", s.pool.Config().ConnConfig.Database)
	s.jumpable() // before the api and the workers connect

	// The provider makes this role and database itself; they are removed here.
	own := fmt.Sprintf("chaos_provider_%d", rand.Uint64())
	t.Cleanup(func() {
		for _, statement := range []string{"DROP DATABASE IF EXISTS " + own + " WITH (FORCE)", "DROP ROLE IF EXISTS " + own} {
			if _, err := s.pool.Exec(ctx, statement); err != nil {
				t.Errorf("%s: %v", statement, err)
			}
		}
	})
	// Above the defaults of 5, 1, 3, 1 and 0.2 percent.
	rate := func(name string, from, to float64) string {
		return fmt.Sprintf("%s=%.1f", name, from+(to-from)*r.Float64())
	}
	rates := []string{rate("PROVIDER_TEMPORARY_ERROR_PERCENT", 10, 18), rate("PROVIDER_PERMANENT_ERROR_PERCENT", 2, 4),
		rate("PROVIDER_DELAY_PERCENT", 4, 7), rate("PROVIDER_DROPPED_PERCENT", 4, 8),
		rate("PROVIDER_RATE_LIMIT_PERCENT", 0.8, 1.5)}
	t.Logf("provider: %s", strings.Join(rates, " "))
	mock := s.spawn("mock-provider", append(rates, "PROVIDER_DELAY=300ms", "PROVIDER_OWNER_DATABASE_URL="+owner,
		"PROVIDER_DATABASE_URL="+s.database(own, "password-of-the-provider", own))...)
	provider := s.listening(mock)
	config := s.pool.Config().Copy()
	config.ConnConfig.Database = own
	if s.records, err = pgxpool.NewWithConfig(ctx, config); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.records.Close)

	api := s.spawn("api", "DATABASE_URL="+onMovedClock(s.database("campaign_app", "password-of-the-process", s.pool.Config().ConnConfig.Database)),
		"MIGRATION_DATABASE_URL="+owner,
		"WORKER_DATABASE_URL="+s.database("campaign_worker", "password-of-the-worker", s.pool.Config().ConnConfig.Database),
		"SEED_PEOPLE=true", "STATIC_DIR="+t.TempDir())
	s.api = s.listening(api)
	s.watch() // the api has migrated by now
	s.proxy = newProxy(t, provider, len(s.workers))
	return s
}

func (s *system) worker(i int) *process {
	return s.spawn("worker", "PROVIDER_URL="+s.proxy.servers[i].URL,
		"DATABASE_URL="+onMovedClock(s.database("campaign_worker", "password-of-the-worker", s.pool.Config().ConnConfig.Database)))
}

// call is one request of the marketer. It may run beside others, so it reports
// errors without ending the test.
func (s *system) call(method, path, key, body string) (int, map[string]any) {
	request, err := http.NewRequest(method, s.api+path, strings.NewReader(body))
	if err != nil {
		s.t.Error(err)
		return 0, nil
	}
	if key != "" {
		request.Header.Set("Idempotency-Key", key)
	}
	response, err := (&http.Client{Timeout: 30 * time.Second}).Do(request)
	if err != nil {
		s.t.Errorf("%s %s: %v", method, path, err)
		return 0, nil
	}
	defer response.Body.Close()
	var answer map[string]any
	read, err := io.ReadAll(response.Body)
	if err != nil || json.Unmarshal(read, &answer) != nil {
		s.t.Errorf("%s %s: %d %q", method, path, response.StatusCode, read)
	}
	return response.StatusCode, answer
}

// repeated makes the same request twice in a row and then 8 times at once, and
// returns the answers, which have to be a success and say the same.
func (s *system) repeated(method, path, key, body string) string {
	s.t.Helper()
	var mu sync.Mutex
	answers := map[string]int{}
	once := func() {
		status, answer := s.call(method, path, key, body)
		text, _ := json.Marshal(answer)
		if status != 200 && status != 201 {
			s.t.Errorf("%s %s again: %d %s", method, path, status, text)
		}
		mu.Lock()
		defer mu.Unlock()
		answers[string(text)]++
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(once)
	}
	wg.Wait() // the first ones at once too
	once()
	once()
	for range 4 {
		wg.Go(once)
	}
	wg.Wait()
	if len(answers) != 1 {
		s.t.Fatalf("rule 1: the same %s %s got different answers: %v", method, path, answers)
	}
	for answer := range answers {
		return answer
	}
	return ""
}

// approve goes from the brief to the approval.
func (s *system) approve(example int) int64 {
	s.t.Helper()
	brief, _ := json.Marshal(map[string]string{"brief": mockllm.Examples[example]})
	key := fmt.Sprintf("%08x-0000-4000-8000-%012x", s.r.Uint32(), example)
	var created struct{ ID int64 }
	if err := json.Unmarshal([]byte(s.repeated("POST", "/api/campaigns", key, string(brief))), &created); err != nil || created.ID == 0 {
		s.t.Fatalf("no campaign: %v", err)
	}
	path := fmt.Sprintf("/api/campaigns/%d", created.ID)
	var version float64
	s.wait("the texts", func() bool {
		_, c := s.call("GET", path, "", "")
		content, _ := c["content"].(map[string]any)
		version, _ = c["version"].(float64)
		return content != nil && content["sms"] != "" && content["body"] != ""
	})
	status, preview := s.call("GET", path+"/approval", "", "")
	if status != 200 {
		s.t.Fatalf("preview: %d %v", status, preview)
	}
	body, _ := json.Marshal(map[string]any{"version": version, "list": preview["list"], "repeats": []int{}})
	s.repeated("POST", path+"/approval", "", string(body))
	return created.ID
}

// audienceIsWhatWasApproved holds the messages of a campaign against the people
// the brief means, with their permissions, before anything is sent.
func (s *system) audienceIsWhatWasApproved(campaign int64, days int, audience string) {
	s.t.Helper()
	since := calendar.Today(time.Now()).AddDays(-days).Start()
	wrong := s.number(`WITH meant AS (
			SELECT p.id, ch.channel FROM people p, (VALUES ('sms'), ('email')) ch(channel)
			WHERE p.id IN (`+audience+`) AND CASE ch.channel WHEN 'sms' THEN p.sms_permission ELSE p.email_permission END
		), queued AS (SELECT person_id, channel FROM messages WHERE campaign_id = $2)
		SELECT count(*) FROM ((TABLE meant EXCEPT ALL TABLE queued) UNION ALL (TABLE queued EXCEPT ALL TABLE meant)) d`,
		since, campaign)
	if wrong != 0 {
		s.t.Errorf("wrong people: %d messages of campaign %d differ from the audience of its brief", wrong, campaign)
	}
}

func (s *system) number(sql string, args ...any) (n int) {
	s.t.Helper()
	if err := s.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		s.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func (s *system) total(campaign int64) int {
	return s.number("SELECT count(*) FROM messages WHERE campaign_id = $1", campaign)
}

// databaseTime is the time of the waits, which the leases are written in.
func (s *system) databaseTime() (now time.Time) {
	if err := s.times.QueryRow(context.Background(), "SELECT steady_now()").Scan(&now); err != nil {
		s.t.Fatal(err)
	}
	return now
}

type message struct {
	id, campaign, person int64
	at                   int // 0: the first campaign
	channel              string
}

// load reads the keys and starts to let the waits pass.
func (s *system) load(ids [2]int64) {
	s.t.Helper()
	rows, err := s.pool.Query(context.Background(), `SELECT c.send_key || ':' || m.person_id || ':' || m.channel,
		m.id, m.campaign_id, m.person_id, m.channel FROM messages m JOIN campaigns c ON c.id = m.campaign_id`)
	if err != nil {
		s.t.Fatal(err)
	}
	s.keys = map[string]message{}
	var key string
	var m message
	if _, err := pgx.ForEachRow(rows, []any{&key, &m.id, &m.campaign, &m.person, &m.channel}, func() error {
		m.at = slices.Index(ids[:], m.campaign)
		s.keys[key] = m
		return nil
	}); err != nil {
		s.t.Fatal(err)
	}
	s.proxy.keys = s.keys
	s.passing.Go(s.letTimePass)
	s.t.Cleanup(s.done)
}

// orphaned matches the messages of which an attempt from before the kill has no
// result long after: no living worker keeps one open that long.
const orphaned = `SELECT m.id FROM messages m JOIN attempts a ON a.message_id = m.id AND a.number = m.attempt
	WHERE m.state = 'sending' AND NOT m.waiting AND a.ended_at IS NULL AND a.leased_at < $1`

// letTimePass moves a message into the past instead of waiting for it: its next
// try, or the end of the lease of the killed worker. That keeps the rules
// meaningful because it is done only to a message nobody holds (it waits, or its
// holder is dead) and of which no request is in the network between the workers
// and the provider: what the lease waits for has happened by then. A wait is cut
// short 2 s after its attempt at the earliest, as long as the first real one, so
// that a late place is still late when the repeat is answered. The hour and the
// 70 minutes are far from what these moves add up to.
func (s *system) letTimePass() {
	ctx := context.Background()
	move := func(which string, by string, args ...any) int64 {
		tag, err := s.times.Exec(ctx, `WITH due AS (
				SELECT id, `+by+` AS by FROM messages WHERE id IN (`+which+`) AND NOT id = ANY($2) FOR UPDATE SKIP LOCKED
			), moved AS (
				UPDATE attempts a SET leased_at = a.leased_at - due.by, sent_at = a.sent_at - due.by,
					ended_at = a.ended_at - due.by FROM due WHERE a.message_id = due.id
			)
			UPDATE messages m SET next_at = steady_now() FROM due WHERE m.id = due.id`, args...)
		if err != nil {
			s.t.Errorf("let time pass: %v", err)
			return 0
		}
		return tag.RowsAffected()
	}
	leases := false
	for {
		select {
		case <-s.finished:
			return
		case <-time.After(200 * time.Millisecond):
		}
		busy := s.proxy.busy()
		move(`SELECT id FROM messages WHERE state = 'sending' AND waiting AND next_at > steady_now() + $1::interval
				AND EXISTS (SELECT FROM attempts w WHERE w.message_id = messages.id AND w.number = messages.attempt
					AND coalesce(w.sent_at, w.leased_at) < steady_now() - interval '2 seconds')`,
			`next_at - steady_now()`, time.Second, busy)
		s.proxy.mu.Lock()
		died, killedAt := s.died, s.killedAt
		s.proxy.mu.Unlock()
		if !leases && !died.IsZero() && time.Since(died) > 12*time.Second {
			leases = true
			s.orphans = int(move(orphaned, `interval '61 seconds'`, killedAt, busy))
		}
	}
}

func (s *system) done() {
	select {
	case <-s.finished:
	default:
		close(s.finished)
	}
	s.passing.Wait()
}

// wait waits for condition, at most 100 s.
func (s *system) wait(what string, condition func() bool) {
	s.t.Helper()
	for deadline := time.Now().Add(100 * time.Second); !condition(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			var states string
			_ = s.pool.QueryRow(context.Background(), `SELECT coalesce(string_agg(s, ', '), '') FROM (
				SELECT campaign_id || ' ' || state || ' ' || count(*) AS s FROM messages GROUP BY campaign_id, state) x`).Scan(&states)
			s.check([2]int64{})
			s.t.Fatalf("rule 5: waited in vain for %s; messages: %s", what, states)
		}
	}
}

// withdrawal is when a person took both permissions back.
type withdrawal struct {
	person int64
	at     time.Time // taken after the commit
	// idle are the keys of the messages nobody held after the commit: every
	// check of them is later, so none may leave.
	idle []string
}

// withdraw takes the permissions of people back, and of some more drawn among
// those whose messages still wait.
func (s *system) withdraw(more int, people []int64) {
	s.t.Helper()
	ctx := context.Background()
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT person_id FROM messages WHERE state = 'queued' ORDER BY person_id`)
	if err != nil {
		s.t.Fatal(err)
	}
	waiting, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		s.t.Fatal(err)
	}
	s.r.Shuffle(len(waiting), func(i, j int) { waiting[i], waiting[j] = waiting[j], waiting[i] })
	for _, person := range append(people, waiting[:min(more, len(waiting))]...) {
		if _, err := s.pool.Exec(ctx, `UPDATE people SET sms_permission = false, email_permission = false
			WHERE id = $1`, person); err != nil {
			s.t.Fatal(err)
		}
		w := withdrawal{person: person, at: time.Now()}
		rows, err := s.pool.Query(ctx, `SELECT c.send_key || ':' || m.person_id || ':' || m.channel
			FROM messages m JOIN campaigns c ON c.id = m.campaign_id
			WHERE m.person_id = $1 AND (m.state = 'queued' OR m.state = 'sending' AND m.waiting)`, person)
		if err != nil {
			s.t.Fatal(err)
		}
		if w.idle, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			s.t.Fatal(err)
		}
		s.proxy.mark(w.idle)
		s.withdrawn = append(s.withdrawn, w)
	}
}

// stop stops a campaign, twice at once and once more.
func (s *system) stop(campaign int64) {
	s.t.Helper()
	path := fmt.Sprintf("/api/campaigns/%d/stop", campaign)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if status, answer := s.call("POST", path, "", ""); status != 200 || answer["stopped"] != true {
				s.t.Errorf("stop: %d %v", status, answer)
			}
		})
	}
	wg.Wait()
	s.stopped = time.Now()
	rows, err := s.pool.Query(context.Background(), `SELECT c.send_key || ':' || m.person_id || ':' || m.channel
		FROM messages m JOIN campaigns c ON c.id = m.campaign_id
		WHERE c.id = $1 AND (m.state IN ('queued', 'cancelled') OR m.state = 'sending' AND m.waiting)`, campaign)
	if err != nil {
		s.t.Fatal(err)
	}
	idle, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		s.t.Fatal(err)
	}
	for _, key := range idle {
		s.cancelled[key] = true
	}
	s.proxy.mark(idle)
	if status, answer := s.call("POST", path, "", ""); status != 200 || answer["stopped"] != true {
		s.t.Errorf("stop again: %d %v", status, answer)
	}
}
