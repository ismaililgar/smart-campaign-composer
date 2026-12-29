package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
)

type contentNow struct {
	Version int
	Content *struct{ State, SMS, Subject, Body string }
}

// contentOf waits until the content of the campaign is in state.
func contentOf(t *testing.T, base string, id int64, state string) contentNow {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		status, body := request(t, "GET", fmt.Sprintf("%s/api/campaigns/%d", base, id), "")
		var c contentNow
		if status != 200 || json.Unmarshal([]byte(body), &c) != nil {
			t.Fatalf("campaign %d: %d %s", id, status, body)
		}
		if c.Content != nil && c.Content.State == state {
			return c
		}
		if time.Now().After(deadline) {
			t.Fatalf("campaign %d: content %s, want %s", id, body, state)
		}
	}
}

func produceContent(t *testing.T, base string, id int64, version, want int) {
	t.Helper()
	status, body := request(t, "POST", fmt.Sprintf("%s/api/campaigns/%d/content", base, id),
		fmt.Sprintf(`{"version":%d}`, version))
	if status != want {
		t.Fatalf("produce content: %d %s, want %d", status, body, want)
	}
}

// writes is the mock for the segment; its content says word, and waits while
// hold is set.
type writes struct {
	word *atomic.Value
	hold *atomic.Bool
	held chan struct{}
}

func newWrites(word string) writes {
	w := writes{&atomic.Value{}, &atomic.Bool{}, make(chan struct{}, 10)}
	w.word.Store(word)
	return w
}

func (w writes) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	if r.Output == nil {
		return mockllm.New().Respond(ctx, r)
	}
	if w.hold.Load() {
		w.held <- struct{}{}
		<-ctx.Done()
		return llm.Response{}, ctx.Err()
	}
	word := w.word.Load().(string)
	answer, err := json.Marshal(map[string]string{"sms": word, "subject": word, "body": word})
	return llm.Response{Text: string(answer)}, err
}

// Row 31. The name starts with TestLogin because it sets the password of the
// role of the app.
func TestLoginOfTheProcessStoppedInTheMiddleOfAProduction(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	model := newWrites("ilkmetin")
	base, stop := serving(t, getenv, model)
	id := post(t, base, everyone)
	first := contentOf(t, base, id, "ready")

	model.hold.Store(true)
	produceContent(t, base, id, first.Version, 202)
	select {
	case <-model.held:
	case <-time.After(10 * time.Second):
		t.Fatal("the LLM was not asked")
	}
	start := time.Now()
	if err := stop(); err != nil {
		t.Errorf("the process ended with %v", err)
	}
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("it took %v to stop", took)
	}

	base, _ = serving(t, getenv, newWrites("yenimetin"))
	c := contentOf(t, base, id, "interrupted")
	if c.Content.SMS != "ilkmetin" || c.Content.Body != "ilkmetin" {
		t.Errorf("the earlier text: %+v", c.Content)
	}
	produceContent(t, base, id, c.Version, 202)
	if c = contentOf(t, base, id, "ready"); c.Content.SMS != "yenimetin" {
		t.Errorf("got %+v", c.Content)
	}
}

// earlier stores a campaign for everyone that has a text.
func earlier(t *testing.T, observer *pgxpool.Pool) (id int64) {
	t.Helper()
	err := observer.QueryRow(context.Background(), `INSERT INTO campaigns
		(brief, state, rule, sms_text, email_subject, email_body)
		VALUES ($1, 'ready', '{"version":1,"everyone":true}', 'ilkmetin', 'ilkmetin', 'ilkmetin') RETURNING id`,
		everyone).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// Row 31.
func TestLoginOfTheProcessKilledInTheMiddleOfAProduction(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, getenv := environment(t)

	child := exec.Command(os.Args[0])
	child.Env = append(os.Environ(), childProcess+"=1")
	for _, name := range []string{"DATABASE_URL", "MIGRATION_DATABASE_URL", "SEED_PEOPLE", "STATIC_DIR"} {
		child.Env = append(child.Env, name+"="+getenv(name))
	}
	child.Stderr = os.Stderr
	out, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { child.Process.Kill() })
	said := make(chan string, 10)
	go func() {
		for lines := bufio.NewScanner(out); lines.Scan(); {
			said <- lines.Text()
		}
		close(said)
	}()
	hear := func(start string) string {
		t.Helper()
		select {
		case line := <-said:
			rest, ok := strings.CutPrefix(line, start)
			if !ok {
				t.Fatalf("the process said %q, want %q", line, start)
			}
			return strings.TrimSpace(rest)
		case <-time.After(30 * time.Second):
			t.Fatalf("the process did not say %q", start)
			return ""
		}
	}
	base := "http://" + hear("listening")
	id := earlier(t, observer)
	produceContent(t, base, id, 1, 202)
	hear("asked")
	if err := child.Process.Kill(); err != nil { // SIGKILL
		t.Fatal(err)
	}
	child.Wait()

	base, _ = running(t, func(ctx context.Context, listen func() (net.Listener, error)) error {
		return run(ctx, getenv, listen)
	})
	c := contentOf(t, base, id, "running")
	produceContent(t, base, id, c.Version, 409)
	if _, err := observer.Exec(context.Background(), "UPDATE campaigns SET content_ends_at = steady_now()"); err != nil {
		t.Fatal(err) // instead of 70 s
	}
	c = contentOf(t, base, id, "interrupted")
	if c.Content.SMS != "ilkmetin" || c.Content.Body != "ilkmetin" {
		t.Errorf("the earlier text: %+v", c.Content)
	}
	produceContent(t, base, id, c.Version, 202)
	contentOf(t, base, id, "ready")
}

// Row 31.
func TestLoginOfTheProcessThatLosesTheDatabaseWhileStoringAText(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, direct := environment(t)
	p, getenv := proxied(t, direct)
	model := newWrites("kayipmetin")
	base, _ := serving(t, getenv, model)
	id := earlier(t, observer)

	caught := p.catch("kayipmetin", false)
	produceContent(t, base, id, 1, 202)
	h := wait(t, caught)
	h.client.Close()
	h.server.Close() // the write is gone for good

	var kept bool
	err := observer.QueryRow(context.Background(), `SELECT sms_text = 'ilkmetin' AND email_body = 'ilkmetin'
		FROM campaigns WHERE id = $1`, id).Scan(&kept)
	if err != nil || !kept {
		t.Fatalf("the earlier text is not intact: %v", err)
	}
	if _, err := observer.Exec(context.Background(), "UPDATE campaigns SET content_ends_at = steady_now()"); err != nil {
		t.Fatal(err) // instead of 70 s
	}
	// The connection of the pool that was cut may fail once before it is replaced.
	var c contentNow
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		status, body := request(t, "GET", fmt.Sprintf("%s/api/campaigns/%d", base, id), "")
		if status == 200 && json.Unmarshal([]byte(body), &c) == nil && c.Content != nil && c.Content.State == "interrupted" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("got %d %s, want an interrupted content", status, body)
		}
	}
	produceContent(t, base, id, c.Version, 202)
	if c = contentOf(t, base, id, "ready"); c.Content.SMS != "kayipmetin" {
		t.Errorf("got %+v", c.Content)
	}
}
