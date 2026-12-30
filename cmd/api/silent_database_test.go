package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/url"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
)

// The process is stopped while the database takes no answer: connections stay
// open, new ones too, and nothing comes back.

// mute is a proxy between the app and its database that can fall silent. It reads
// the messages of the app to tell which statement is being run, so the tests
// connect without TLS.
type mute struct {
	mu      sync.Mutex
	conns   []net.Conn
	silent  bool
	chosen  *regexp.Regexp // of the SQL or the message that silences; nil: none
	forward bool           // whether that message still reaches the database
	fired   chan struct{}
}

func muted(t *testing.T, getenv func(string) string) (*mute, func(string) string) {
	t.Helper()
	address, err := url.Parse(getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p, target := &mute{}, address.Host
	t.Cleanup(func() {
		listener.Close()
		p.answerAgain()
	})
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			go p.serve(client, target)
		}
	}()
	address.Host = listener.Addr().String()
	return p, func(name string) string {
		if name == "DATABASE_URL" {
			return address.String()
		}
		return getenv(name)
	}
}

func (p *mute) isSilent() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.silent
}

func (p *mute) serve(client net.Conn, target string) {
	p.mu.Lock()
	p.conns = append(p.conns, client)
	silent := p.silent
	p.mu.Unlock()
	if silent {
		io.Copy(io.Discard, client) // held open, never answered
		return
	}
	server, err := net.Dial("tcp", target)
	if err != nil {
		client.Close()
		return
	}
	p.mu.Lock()
	p.conns = append(p.conns, server)
	p.mu.Unlock()
	go func() {
		buffer := make([]byte, 64<<10)
		for {
			n, err := server.Read(buffer)
			if n > 0 && !p.isSilent() {
				client.Write(buffer[:n])
			}
			if err != nil {
				if !p.isSilent() {
					client.Close()
				}
				return
			}
		}
	}()
	statements := &reader{named: map[string]string{}}
	buffer := make([]byte, 64<<10)
	for {
		n, err := client.Read(buffer)
		if n > 0 && p.pass(statements.read(buffer[:n]), buffer[:n]) {
			server.Write(buffer[:n])
		}
		if err != nil {
			// A silent database does not see that the app has gone.
			if !p.isSilent() {
				server.Close()
			}
			return
		}
	}
}

// pass says whether chunk, which runs texts, still reaches the database.
func (p *mute) pass(texts []string, chunk []byte) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.silent {
		return false
	}
	if p.chosen == nil {
		return true
	}
	hit := p.chosen.Match(chunk) && len(texts) > 0
	for _, text := range texts {
		hit = hit || p.chosen.MatchString(text)
	}
	if !hit {
		return true
	}
	p.silent, p.chosen = true, nil
	close(p.fired)
	return p.forward
}

// silenceAt makes the proxy fall silent at the first statement that runs and
// matches pattern, in its SQL or its parameters.
func (p *mute) silenceAt(pattern string, forward bool) <-chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.chosen, p.forward, p.fired = regexp.MustCompile(pattern), forward, make(chan struct{})
	return p.fired
}

func (p *mute) silence() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.silent = true
}

// answerAgain drops what was held: the database then sees the end of every
// connection of the process.
func (p *mute) answerAgain() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.silent, p.chosen = false, nil
	for _, c := range p.conns {
		c.Close()
	}
	p.conns = nil
}

// reader follows the messages of one connection of the app.
type reader struct {
	rest    []byte
	started bool
	named   map[string]string // prepared statement to its SQL
}

// read returns the SQL of every statement that chunk runs.
func (r *reader) read(chunk []byte) (run []string) {
	r.rest = append(r.rest, chunk...)
	text := func(b []byte) (string, []byte) {
		s, rest, _ := bytes.Cut(b, []byte{0})
		return string(s), rest
	}
	for {
		if !r.started {
			if len(r.rest) < 8 || len(r.rest) < int(binary.BigEndian.Uint32(r.rest)) {
				return run
			}
			r.started = binary.BigEndian.Uint32(r.rest[4:]) == 196608
			r.rest = r.rest[binary.BigEndian.Uint32(r.rest):]
			continue
		}
		if len(r.rest) < 5 || len(r.rest) < 1+int(binary.BigEndian.Uint32(r.rest[1:])) {
			return run
		}
		end := 1 + int(binary.BigEndian.Uint32(r.rest[1:]))
		kind, body := r.rest[0], r.rest[5:end]
		r.rest = r.rest[end:]
		switch kind {
		case 'Q':
			sql, _ := text(body)
			run = append(run, sql)
		case 'P':
			name, after := text(body)
			r.named[name], _ = text(after)
		case 'B':
			_, after := text(body)
			name, _ := text(after)
			run = append(run, r.named[name])
		}
	}
}

// stoppable is serving, with a stop that says how long the process needed to
// end. The one of serving gives up at 20 s, without saying whether it ended.
func stoppable(t *testing.T, getenv func(string) string, client llm.Client) (string, func()) {
	t.Helper()
	s, err := readSettings(getenv)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	addresses, ended := make(chan string, 1), make(chan error, 1)
	go func() {
		ended <- serve(ctx, s, httpapi.LLM{Client: client}, func() (net.Listener, error) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err == nil {
				addresses <- listener.Addr().String()
			}
			return listener, err
		})
	}()
	// A panic in the process would end the test run.
	stop := func() {
		t.Helper()
		start := time.Now()
		cancel()
		select {
		case err := <-ended:
			took := time.Since(start)
			t.Logf("the stop took %v and returned %v", took.Round(time.Millisecond), err)
			if took > stopBound {
				t.Errorf("it took %v to stop", took)
			}
		case <-time.After(60 * time.Second):
			t.Fatal("the process did not end")
		}
	}
	select {
	case address := <-addresses:
		return "http://" + address, stop
	case err := <-ended:
		t.Fatalf("the process ended: %v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("the process does not listen")
	}
	return "", nil
}

// stopBound is the 20 s recorded in ticket 03: the 5 s of a query and the 15 s
// pgx gives a connection it closes. One second more is left for the machine.
const stopBound = 21 * time.Second

func silenced(t *testing.T, fired <-chan struct{}) {
	t.Helper()
	select {
	case <-fired:
	case <-time.After(10 * time.Second):
		t.Fatal("the statement did not pass the proxy")
	}
}

// shows waits until the database shows what the query asks about.
func shows(t *testing.T, observer *pgxpool.Pool, query string, args ...any) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var is bool
		if err := observer.QueryRow(context.Background(), query, args...).Scan(&is); err != nil {
			t.Fatal(err)
		}
		if is {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the statement arrived and is not stored: %s", query)
		}
	}
}

// producesAgain checks, on a new process, that the campaign has one text as a
// whole, is running for at most 70 s more and can then be produced again with
// one call.
func producesAgain(t *testing.T, observer *pgxpool.Pool, getenv func(string) string, id int64, kept string) {
	t.Helper()
	ctx := context.Background()
	quiet(t, observer)
	model := countedWrites{newWrites("sonmetin"), &atomic.Int32{}}
	base, _ := serving(t, getenv, model)
	read := func() (c contentNow) {
		status, body := request(t, "GET", fmt.Sprintf("%s/api/campaigns/%d", base, id), "")
		if status != 200 || json.Unmarshal([]byte(body), &c) != nil || c.Content == nil {
			t.Fatalf("campaign %d: %d %s", id, status, body)
		}
		return c
	}
	c := read()
	if c.Content.SMS != kept || c.Content.Subject != kept || c.Content.Body != kept {
		t.Errorf("the text %+v, want %q as a whole", c.Content, kept)
	}
	if c.Content.State == "running" {
		var bounded bool
		err := observer.QueryRow(ctx, `SELECT content_ends_at <= steady_now() + interval '70 seconds'
			FROM campaigns WHERE id = $1`, id).Scan(&bounded)
		if err != nil || !bounded {
			t.Errorf("running for more than 70 s: %v", err)
		}
		if _, err := observer.Exec(ctx, "UPDATE campaigns SET content_ends_at = steady_now() WHERE id = $1", id); err != nil {
			t.Fatal(err) // instead of 70 s
		}
		c = read()
	}
	if c.Content.State != "ready" && c.Content.State != "interrupted" {
		t.Errorf("the content is %s, want ready or interrupted", c.Content.State)
	}
	if n := model.asked.Load(); n != 0 {
		t.Errorf("%d calls before anyone asked", n)
	}
	produceContent(t, base, id, c.Version, 202)
	c = contentOf(t, base, id, "ready")
	if c.Content.SMS != "sonmetin" || c.Content.Subject != "sonmetin" || c.Content.Body != "sonmetin" {
		t.Errorf("produced again: %+v", c.Content)
	}
	if n := model.asked.Load(); n != 1 {
		t.Errorf("%d calls, want exactly one more", n)
	}
}

// Row 31. The names start with TestLogin because they set the password of the
// role of the app. The cases run side by side: all set the same password.
func TestLoginOfTheProcessStoppedWhileTheDatabaseIsSilentInAProduction(t *testing.T) {
	t.Parallel()
	const claim = `(?i)update\s+campaigns`
	for _, c := range []struct {
		name    string
		at      string // the statement that gets no answer; "" while the LLM works
		forward bool
		kept    string
	}{
		{"while the LLM works", "", false, "ilkmetin"},
		{"the write of the text never arrives", "yenimetin", false, "ilkmetin"},
		{"the write of the text is not answered", "yenimetin", true, "yenimetin"},
		{"the claim never arrives", claim, false, "ilkmetin"},
		{"the claim is not answered", claim, true, "ilkmetin"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dbtest.ShareAppRole(t)
			observer, direct := environment(t)
			p, getenv := muted(t, direct)
			model := newWrites("yenimetin")
			model.hold.Store(c.at != "yenimetin")
			base, stop := stoppable(t, getenv, model)
			id := earlier(t, observer)

			var fired <-chan struct{}
			if c.at != "" {
				fired = p.silenceAt(c.at, c.forward)
			}
			done := posting(fmt.Sprintf("%s/api/campaigns/%d/content", base, id), `{"version":1}`, "")
			switch c.at {
			case "":
				select {
				case <-model.held:
				case <-time.After(10 * time.Second):
					t.Fatal("the LLM was not asked")
				}
				p.silence()
			default:
				silenced(t, fired)
			}
			if c.forward && c.at == claim {
				shows(t, observer, "SELECT content_attempt = 1 FROM campaigns WHERE id = $1", id)
			}
			if c.forward && c.at == "yenimetin" {
				shows(t, observer, "SELECT sms_text = 'yenimetin' FROM campaigns WHERE id = $1", id)
			}
			stop()
			p.answerAgain()
			<-done
			producesAgain(t, observer, direct, id, c.kept)
		})
	}
}

// Row 40.
func TestLoginOfTheProcessStoppedWhileTheDatabaseIsSilentInAnApproval(t *testing.T) {
	t.Parallel()
	const insert, commit = `(?i)insert\s+into\s+messages`, `(?i)^\s*commit`
	for _, c := range []struct {
		name    string
		at      string
		forward bool
	}{
		{"the insert never arrives", insert, false},
		{"the insert is not answered", insert, true},
		{"the commit never arrives", commit, false},
		{"the commit is not answered", commit, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dbtest.ShareAppRole(t)
			observer, direct := environment(t)
			p, getenv := muted(t, direct)
			base, stop := stoppable(t, getenv, mockllm.New())
			id, people := fresh(t, observer, 1)
			want := expected(people, "Merhaba {{first_name}}", "Konu {{city}}", "Metin {{last_name}}")
			if len(want) == 0 {
				t.Fatalf("nobody in campaign %d", id)
			}
			body := approvalBody(t, base, id, 1)

			fired := p.silenceAt(c.at, c.forward)
			done := posting(fmt.Sprintf("%s/api/campaigns/%d/approval", base, id), body, "")
			silenced(t, fired)
			if c.forward && c.at == commit {
				shows(t, observer, "SELECT approved_at IS NOT NULL FROM campaigns WHERE id = $1", id)
			}
			stop()
			p.answerAgain()
			if got := <-done; got.status == 200 {
				t.Errorf("answered 200 %s although the database said nothing", got.body)
			}
			quiet(t, observer)
			approved := allOrNothing(t, observer, id, want)
			if wantApproved := c.forward && c.at == commit; approved != wantApproved {
				t.Errorf("approved %v, want %v", approved, wantApproved)
			}

			base, _ = serving(t, direct, mockllm.New())
			status, answer := request(t, "POST", fmt.Sprintf("%s/api/campaigns/%d/approval", base, id), body)
			var receipt struct{ SMS, Email int }
			sms := 0
			for key := range want {
				if key[len(key)-3:] == "sms" {
					sms++
				}
			}
			if status != 200 || json.Unmarshal([]byte(answer), &receipt) != nil ||
				receipt.SMS != sms || receipt.Email != len(want)-sms {
				t.Errorf("the same approval again: %d %s, want %d SMS and %d email", status, answer, sms, len(want)-sms)
			}
			if !allOrNothing(t, observer, id, want) {
				t.Error("not approved afterwards")
			}
		})
	}
}
