package httpapi_test

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
)

// lines is where the log is read from: the only sign that a write was given up.
type lines chan string

func (l lines) Write(p []byte) (int, error) {
	select {
	case l <- string(p):
	default:
	}
	return len(p), nil
}

func logged(t *testing.T) lines {
	l := make(lines, 100)
	log.SetOutput(io.MultiWriter(l, os.Stderr))
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return l
}

// failure waits until the write of campaign id is reported as failed.
func (l lines) failure(t *testing.T, id int64) string {
	t.Helper()
	deadline := time.After(20 * time.Second)
	for {
		select {
		case line := <-l:
			if strings.Contains(line, fmt.Sprintf("campaign %d: finish campaign %d:", id, id)) {
				return line
			}
		case <-deadline:
			t.Fatalf("the write of campaign %d was not given up", id)
		}
	}
}

// onFirst is the mock, running do before its first answer.
func onFirst(do func()) httpapi.LLM {
	var asked atomic.Int32
	mock := mockllm.New()
	return httpapi.LLM{Client: client(func(ctx context.Context, r llm.Request) (llm.Response, error) {
		if asked.Add(1) == 1 {
			do()
		}
		return mock.Respond(ctx, r)
	})}
}

// unstored checks that nothing of a result is kept, and that a new attempt after
// the end of this one gives the rule.
func (s site) unstored(t *testing.T, id int64, allow func()) {
	t.Helper()
	ctx := context.Background()
	var nothing bool
	err := s.owner.QueryRow(ctx,
		"SELECT state = 'preparing' AND rule IS NULL AND message = '' FROM campaigns WHERE id = $1", id).Scan(&nothing)
	if err != nil || !nothing {
		t.Errorf("something of the result is stored: %v", err)
	}
	if c := s.get(t, id); c.State != "preparing" || c.Conditions != nil {
		t.Errorf("got %+v, want preparing", c)
	}
	s.send(t, "GET", "/api/campaigns", "", 200, nil)

	s.exec(t, "UPDATE campaigns SET attempt_ends_at = now() WHERE id = $1", id) // instead of 70 s
	if c := s.get(t, id); c.State != "interrupted" || !c.CanRetry {
		t.Errorf("after the attempt: %+v", c)
	}
	allow()
	s.send(t, "POST", fmt.Sprintf("/api/campaigns/%d/segment", id), "", 202, nil)
	if c := s.settled(t, id); c.State != "ready" || c.Conditions == nil || c.Conditions.Text != "Herkes" {
		t.Errorf("the new attempt: %+v", c)
	}
}

// Row 44.
func TestAResultTheDatabaseRefuses(t *testing.T) {
	l := logged(t)
	var s site
	s = newSite(t, onFirst(func() { s.exec(t, "REVOKE UPDATE ON campaigns FROM campaign_app") }))
	id := s.post(t, "Herkese indirim gönder")
	if line := l.failure(t, id); !strings.Contains(line, "permission denied") {
		t.Errorf("the write failed with %q, want a refusal", line)
	}
	s.unstored(t, id, func() {
		s.exec(t, `GRANT UPDATE (state, rule, message, attempt, attempt_ends_at, sms_on, email_on, unanswered,
			segment_by,
			channels_stated, turkish_stated, tone) ON campaigns TO campaign_app`)
	})
}

// Row 44: the write may take 5 s.
func TestAResultTheDatabaseBlocksForTooLong(t *testing.T) {
	l := logged(t)
	ctx := context.Background()
	var s site
	var blockedAt time.Time
	var release func()
	s = newSite(t, onFirst(func() {
		tx, err := s.owner.Begin(ctx)
		if err != nil {
			t.Error(err)
			return
		}
		release = func() { tx.Rollback(ctx) }
		if _, err := tx.Exec(ctx, "SELECT 1 FROM campaigns FOR UPDATE"); err != nil {
			t.Error(err)
		}
		blockedAt = time.Now()
	}))
	// Before the preparations are stopped, so that a write without a limit ends.
	t.Cleanup(func() {
		if release != nil {
			release()
		}
	})
	id := s.post(t, "Herkese indirim gönder")
	l.failure(t, id)
	if took := time.Since(blockedAt); took < 4*time.Second || took > 10*time.Second {
		t.Errorf("the write was given up after %v, want about 5 s", took)
	}
	s.send(t, "GET", "/api/campaigns", "", 200, nil) // still serving while the row is locked

	// The write is cancelled in the database too before the lock goes.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var waiting int
		err := s.owner.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the write still waits in the database")
		}
	}
	release()
	s.unstored(t, id, func() {})
}
