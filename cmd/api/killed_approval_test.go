package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/mockllm"
)

// childThrough starts the process as a child that can be killed, and returns its
// address.
func childThrough(t *testing.T, getenv func(string) string) (base string, kill func()) {
	t.Helper()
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
	dead := false
	kill = func() {
		if dead {
			return
		}
		dead = true
		child.Process.Kill() // SIGKILL
		child.Wait()
	}
	t.Cleanup(kill)
	said := make(chan string, 10)
	go func() {
		for lines := bufio.NewScanner(out); lines.Scan(); {
			said <- lines.Text()
		}
		close(said)
	}()
	select {
	case line := <-said:
		return "http://" + strings.TrimPrefix(line, "listening "), kill
	case <-time.After(30 * time.Second):
		t.Fatal("the process does not listen")
	}
	return "", nil
}

// Row 40: killed at each message of the approval in turn, so also between the
// insert of the messages and the commit. The name starts with TestLogin because
// it sets the password of the role of the app.
func TestLoginOfTheProcessKilledAtEveryPointOfAnApproval(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, direct := environment(t)
	p, getenv := cutting(t, direct)
	after, _ := serving(t, direct, mockllm.New()) // goes on after each kill

	// The ids of messages are taken also by an insert that is rolled back.
	taken := func() (n int64) {
		t.Helper()
		err := observer.QueryRow(context.Background(),
			"SELECT coalesce(pg_sequence_last_value(pg_get_serial_sequence('messages', 'id')), 0)").Scan(&n)
		if err != nil {
			t.Fatalf("the ids of messages: %v", err)
		}
		return n
	}
	kills, afterInsert := 0, 0
	for n := 1; ; n++ {
		if n > 39 {
			t.Fatal("the approval never gets through")
		}
		base, kill := childThrough(t, getenv)
		id, people := fresh(t, observer, n)
		want := expected(people, "Merhaba {{first_name}}", "Konu {{city}}", "Metin {{last_name}}")
		body := approvalBody(t, base, id, 1)
		before := taken()

		last := nth(n)
		committed := false
		p.arm(false, true, func(message []byte) bool {
			hit := last(message)
			// Nothing after the commit is a point inside the transaction.
			if !hit && bytes.Contains(bytes.ToLower(message), []byte("commit")) {
				committed = true
			}
			return hit
		})
		answered := posting(fmt.Sprintf("%s/api/campaigns/%d/approval", base, id), body, "")
		var got reply
		cut := false
		select {
		case <-p.cut:
			cut = true
		case got = <-answered:
		case <-time.After(15 * time.Second):
			t.Fatalf("point %d: neither cut nor answered", n)
		}
		p.arm(false, false, nil)
		if !cut {
			if got.status != 200 || !allOrNothing(t, observer, id, want) {
				t.Errorf("point %d, not cut: %d %s", n, got.status, got.body)
			}
			kill()
			break
		}
		kill()
		<-answered
		quiet(t, observer)
		if committed {
			t.Logf("point %d is after the commit", n)
			break
		}
		kills++
		if allOrNothing(t, observer, id, want) {
			t.Errorf("point %d: approved although the commit never reached the database", n)
		}
		if taken() > before {
			afterInsert++
		}
		approveAgain(t, after, id, body)
		if !allOrNothing(t, observer, id, want) {
			t.Errorf("point %d: not approved afterwards", n)
		}
	}
	t.Logf("%d kills, %d of them after the insert", kills, afterInsert)
	if kills < 3 || afterInsert == 0 {
		t.Errorf("%d kills, %d after the insert; want the commit to be reached", kills, afterInsert)
	}
}
