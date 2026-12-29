package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
)

// childProcess makes the test binary serve, so that a test can kill it.
const childProcess = "API_TEST_SERVES"

func TestMain(m *testing.M) {
	if os.Getenv(childProcess) == "" {
		os.Exit(m.Run())
	}
	s, err := readSettings(os.Getenv)
	if err == nil {
		err = serve(context.Background(), s, httpapi.LLM{Client: silent{}}, func() (net.Listener, error) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err == nil {
				fmt.Println("listening", listener.Addr())
			}
			return listener, err
		})
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

// silent is an LLM that never answers.
type silent struct{}

func (silent) Respond(ctx context.Context, _ llm.Request) (llm.Response, error) {
	fmt.Println("asked")
	<-ctx.Done()
	return llm.Response{}, ctx.Err()
}

// Row 45. The name starts with TestLogin because it sets the password of the
// role of the app.
func TestLoginOfTheProcessAfterItWasKilled(t *testing.T) {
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

	id := post(t, "http://"+hear("listening"), everyone)
	hear("asked")
	if err := child.Process.Kill(); err != nil { // SIGKILL
		t.Fatal(err)
	}
	if err := child.Wait(); err == nil || !strings.Contains(err.Error(), "killed") {
		t.Fatalf("the process ended with %v, want killed", err)
	}

	ctx := context.Background()
	var kept bool
	err = observer.QueryRow(ctx, `SELECT brief = $2 AND state = 'preparing' AND rule IS NULL AND attempt_ends_at > steady_now()
		FROM campaigns WHERE id = $1`, id, everyone).Scan(&kept)
	if err != nil || !kept {
		t.Fatalf("after the kill the brief is not waiting in its attempt: %v", err)
	}

	base, _ := running(t, func(ctx context.Context, listen func() (net.Listener, error)) error {
		return run(ctx, getenv, listen)
	})
	retry := fmt.Sprintf("%s/api/campaigns/%d/segment", base, id)
	reaches(t, base, id, "preparing")
	if status, body := request(t, "POST", retry, ""); status != 409 {
		t.Fatalf("a new attempt before the end: %d %s, want 409", status, body)
	}
	if _, err := observer.Exec(ctx, "UPDATE campaigns SET attempt_ends_at = steady_now() WHERE id = $1", id); err != nil {
		t.Fatal(err) // instead of 70 s
	}
	reaches(t, base, id, "interrupted")
	if status, body := request(t, "POST", retry, ""); status != 202 {
		t.Fatalf("a new attempt after the end: %d %s, want 202", status, body)
	}
	if c := reaches(t, base, id, "ready"); c.Conditions == nil || c.Conditions.Text != "Herkes" {
		t.Errorf("conditions %+v", c.Conditions)
	}
}
