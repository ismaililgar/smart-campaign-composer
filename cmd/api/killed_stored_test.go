package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
)

// counted is the mock, counting how often it is asked.
type counted struct{ asked *atomic.Int32 }

func (c counted) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	if r.Output == nil { // not the content call
		c.asked.Add(1)
	}
	return mockllm.New().Respond(ctx, r)
}

// sendKeyed sends the brief with a key, as the page does.
func sendKeyed(base, brief, key string) (int, string, error) {
	req, err := http.NewRequest("POST", base+"/api/campaigns", strings.NewReader(`{"brief":"`+brief+`"}`))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Idempotency-Key", key)
	response, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return 0, "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	return response.StatusCode, strings.TrimSpace(string(body)), err
}

// Row 49: killed when the brief is stored and nothing has been done with it.
func TestLoginOfTheProcessKilledBeforeItPrepares(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, direct := environment(t)
	p, getenv := proxied(t, direct)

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
	var base string
	select {
	case line := <-said:
		base = "http://" + strings.TrimPrefix(line, "listening ")
	case <-time.After(30 * time.Second):
		t.Fatal("the process does not listen")
	}

	const brief, key = "Herkese indirim gönder", "7d9a3f2e-1b4c-4a8d-9e6f-0c5b2a1d8e47"
	// The INSERT reaches the database; its answer never reaches the process.
	caught := p.catch(brief, true)
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		if status, body, err := sendKeyed(base, brief, key); err == nil {
			t.Errorf("answered %d %s before the kill", status, body)
		}
	}()
	wait(t, caught)
	ctx := context.Background()
	var id int64
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		err := observer.QueryRow(ctx, "SELECT id FROM campaigns WHERE brief = $1 AND state = 'preparing'", brief).Scan(&id)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the brief is not stored: %v", err)
		}
	}
	if err := child.Process.Kill(); err != nil { // SIGKILL
		t.Fatal(err)
	}
	for line := range said { // until the output of the dead process ends
		t.Errorf("before it was killed the process said %q, want the LLM not asked", line)
	}
	child.Wait()
	<-answered

	if _, _, err := sendKeyed(base, brief, key); err == nil {
		t.Error("the dead process answered")
	}

	var asked atomic.Int32
	base, _ = serving(t, direct, counted{&asked})
	again := func() {
		t.Helper()
		status, body, err := sendKeyed(base, brief, key)
		if err != nil || status != 200 || body != fmt.Sprintf(`{"id":%d}`, id) {
			t.Fatalf("sent again: %d %s %v, want 200 with %d", status, body, err, id)
		}
	}
	one := func() {
		t.Helper()
		var campaigns, attempts int
		var kept string
		err := observer.QueryRow(ctx, "SELECT count(*), sum(attempt), min(brief) FROM campaigns").Scan(&campaigns, &attempts, &kept)
		if err != nil || campaigns != 1 || attempts != 1 || kept != brief {
			t.Fatalf("%d campaigns, %d attempts, %q, %v; want the one brief", campaigns, attempts, kept, err)
		}
	}
	again()
	one()
	reaches(t, base, id, "preparing")
	if _, err := observer.Exec(ctx, "UPDATE campaigns SET attempt_ends_at = steady_now() WHERE id = $1", id); err != nil {
		t.Fatal(err) // instead of 70 s
	}
	reaches(t, base, id, "interrupted")
	again()
	one()
	if n := asked.Load(); n != 0 {
		t.Errorf("sending again asked the LLM %d times", n)
	}
	status, body := request(t, "POST", fmt.Sprintf("%s/api/campaigns/%d/segment", base, id), "")
	if status != 202 {
		t.Fatalf("try again: %d %s", status, body)
	}
	if c := reaches(t, base, id, "ready"); c.Conditions == nil || c.Conditions.Text != "Herkes" || asked.Load() != 1 {
		t.Errorf("conditions %+v, the LLM asked %d times", c.Conditions, asked.Load())
	}
}
