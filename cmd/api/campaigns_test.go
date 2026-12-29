package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
)

type shown struct {
	ID         int64  `json:"id"`
	State      string `json:"state"`
	Conditions *struct {
		Text     string `json:"text"`
		Children []struct {
			Text string `json:"text"`
		} `json:"children"`
	} `json:"conditions"`
}

func decode(t *testing.T, body string, into any) {
	t.Helper()
	if err := json.Unmarshal([]byte(body), into); err != nil {
		t.Fatalf("%q: %v", body, err)
	}
}

// post stores a brief and returns the id of its campaign.
func post(t *testing.T, base, brief string) int64 {
	t.Helper()
	body, err := json.Marshal(map[string]string{"brief": brief})
	if err != nil {
		t.Fatal(err)
	}
	status, answer := request(t, "POST", base+"/api/campaigns", string(body))
	if status != 201 {
		t.Fatalf("POST /api/campaigns = %d %s", status, answer)
	}
	var created shown
	decode(t, answer, &created)
	return created.ID
}

// reaches waits until the campaign is in state.
func reaches(t *testing.T, base string, id int64, state string) shown {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		status, body := request(t, "GET", fmt.Sprintf("%s/api/campaigns/%d", base, id), "")
		if status != 200 {
			t.Fatalf("campaign %d: %d %s", id, status, body)
		}
		var c shown
		decode(t, body, &c)
		if c.State == state {
			return c
		}
		if time.Now().After(deadline) {
			t.Fatalf("campaign %d is %s, want %s", id, c.State, state)
		}
	}
}

// Test 2. The name starts with TestLogin because it sets the password of the
// role of the app.
func TestLoginOfTheProcessTurnsABriefIntoASegment(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	base, _ := running(t, func(ctx context.Context, listen func() (net.Listener, error)) error {
		return run(ctx, getenv, listen)
	})

	var info struct {
		Mock     bool
		Examples []string
	}
	status, body := request(t, "GET", base+"/api/llm", "")
	if status != 200 {
		t.Fatalf("GET /api/llm = %d %s", status, body)
	}
	decode(t, body, &info)
	if !info.Mock || !reflect.DeepEqual(info.Examples, mockllm.Examples) || len(info.Examples) == 0 {
		t.Fatalf("llm: %+v, want the mock and its examples", info)
	}

	const brief = "Son 30 günde sepetine ürün ekleyen ve son 30 günde alışveriş yapmayan İstanbul'daki " +
		"kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun."
	id := post(t, base, brief)
	c := reaches(t, base, id, "ready")
	var got []string
	if c.Conditions != nil {
		got = append(got, c.Conditions.Text)
		for _, child := range c.Conditions.Children {
			got = append(got, child.Text)
		}
	}
	want := []string{"Tümü sağlanmalı", "Son 30 günde sepete ürün ekledi", "Son 30 günde alışveriş yapmadı", "Şehir: İstanbul"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("conditions %q, want %q", got, want)
	}

	var counts struct {
		Selected, Reachable struct{ Total int }
	}
	status, body = request(t, "GET", fmt.Sprintf("%s/api/campaigns/%d/recipients", base, id), "")
	if status != 200 {
		t.Fatalf("recipients = %d %s", status, body)
	}
	decode(t, body, &counts)
	if counts.Selected.Total != 269 || counts.Reachable.Total != 4418 {
		t.Errorf("selected %d of %d, want 269 of 4418", counts.Selected.Total, counts.Reachable.Total)
	}

	var list struct{ Campaigns []struct{ ID int64 } }
	status, body = request(t, "GET", base+"/api/campaigns", "")
	decode(t, body, &list)
	if status != 200 || len(list.Campaigns) != 1 || list.Campaigns[0].ID != id {
		t.Errorf("list = %d %s", status, body)
	}
}

// slow is the mock, answering only when released.
type slow struct {
	entered chan struct{} // receives when a request arrives
	release chan struct{}
}

func newSlow() slow { return slow{make(chan struct{}, 10), make(chan struct{})} }

func (s slow) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	s.entered <- struct{}{}
	select {
	case <-s.release:
		return mockllm.New().Respond(ctx, r)
	case <-ctx.Done():
		return llm.Response{}, ctx.Err()
	}
}

func (s slow) waitEntered(t *testing.T) {
	t.Helper()
	select {
	case <-s.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the LLM was not asked")
	}
}

// serving starts the process with client as its LLM.
func serving(t *testing.T, getenv func(string) string, client llm.Client) (string, func() error) {
	t.Helper()
	s, err := readSettings(getenv)
	if err != nil {
		t.Fatal(err)
	}
	return running(t, func(ctx context.Context, listen func() (net.Listener, error)) error {
		return serve(ctx, s, httpapi.LLM{Client: client}, listen)
	})
}

const everyone = "Herkese indirim gönder"

// Test 33: the browser leaves before the answer.
func TestLoginOfTheProcessFinishesWithoutTheBrowser(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, getenv := environment(t)
	model := newSlow()
	base, _ := serving(t, getenv, model)

	conn, err := net.Dial("tcp", strings.TrimPrefix(base, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	body := `{"brief":"` + everyone + `"}`
	fmt.Fprintf(conn, "POST /api/campaigns HTTP/1.1\r\nHost: x\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
	conn.Close()

	model.waitEntered(t)
	close(model.release)
	var id int64
	if err := observer.QueryRow(context.Background(), "SELECT id FROM campaigns").Scan(&id); err != nil {
		t.Fatal(err)
	}
	reaches(t, base, id, "ready")
}

// Test 33: the process is stopped in the middle of an attempt.
func TestLoginOfTheProcessStopsInTheMiddleOfAnAttempt(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, getenv := environment(t)
	model := newSlow()
	base, stop := serving(t, getenv, model)
	id := post(t, base, everyone)
	model.waitEntered(t)

	start := time.Now()
	if err := stop(); err != nil {
		t.Errorf("the process ended with %v", err)
	}
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("it took %v to stop", took)
	}
	var state string
	var ended bool
	err := observer.QueryRow(context.Background(),
		"SELECT state, attempt_ends_at <= steady_now() FROM campaigns WHERE id = $1", id).Scan(&state, &ended)
	if err != nil || state != "preparing" || !ended {
		t.Errorf("after the stop: %s, ended %v, %v; want an ended attempt", state, ended, err)
	}

	quick := newSlow()
	close(quick.release)
	base, _ = serving(t, getenv, quick)
	reaches(t, base, id, "interrupted")
	status, body := request(t, "POST", fmt.Sprintf("%s/api/campaigns/%d/segment", base, id), "")
	if status != 202 {
		t.Fatalf("try again: %d %s", status, body)
	}
	reaches(t, base, id, "ready")
}

// broken panics on the first request and fails on the later ones.
type broken struct{ asked chan struct{} }

func (b broken) Respond(context.Context, llm.Request) (llm.Response, error) {
	select {
	case b.asked <- struct{}{}:
		panic("the LLM code is broken")
	default:
		return llm.Response{}, errors.New("broken")
	}
}

// Test 33: the LLM code panics.
func TestLoginOfTheProcessSurvivesAPanicInThePreparation(t *testing.T) {
	dbtest.LockAppRole(t)
	_, getenv := environment(t)
	base, _ := serving(t, getenv, broken{make(chan struct{}, 1)})
	reaches(t, base, post(t, base, "first"), "failed")
	reaches(t, base, post(t, base, "second"), "failed")
}
