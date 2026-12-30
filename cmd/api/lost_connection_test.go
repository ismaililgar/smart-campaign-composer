package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
)

// Row 50: the connection to the database is lost while a result is stored.

const (
	izmir = "İzmir'de yaşayan müşterilere indirim gönder"
	// inResult is in the parameters of the write of a rule and nowhere else.
	inResult = `"version":1`
)

// gated is the mock, answering the brief of izmir only once released.
type gated struct {
	entered, release chan struct{}
}

func (g gated) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	if strings.Contains(r.Messages[0].Text, "İzmir") {
		g.entered <- struct{}{}
		select {
		case <-g.release:
		case <-ctx.Done():
			return llm.Response{}, ctx.Err()
		}
	}
	return mockllm.New().Respond(ctx, r)
}

// lost starts the process behind a proxy and stores the brief of izmir, whose
// result is not written yet.
func lost(t *testing.T) (observer *pgxpool.Pool, p *proxy, base string, model gated, id int64) {
	t.Helper()
	observer, direct := environment(t)
	p, getenv := proxied(t, direct)
	model = gated{make(chan struct{}, 10), make(chan struct{}, 10)}
	base, _ = serving(t, getenv, model)
	id = post(t, base, izmir)
	select {
	case <-model.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the LLM was not asked")
	}
	return observer, p, base, model, id
}

// row is the campaign as stored; its first part changes with every write.
func row(t *testing.T, observer *pgxpool.Pool, id int64) (version, content string) {
	t.Helper()
	err := observer.QueryRow(context.Background(), `SELECT xmin::text,
		concat_ws('|', brief, state, coalesce(rule::text, 'no rule'), message, attempt)
		FROM campaigns WHERE id = $1`, id).Scan(&version, &content)
	if err != nil {
		t.Fatal(err)
	}
	return version, content
}

func ownConditions(t *testing.T, base string, id int64, want string) {
	t.Helper()
	c := reaches(t, base, id, "ready")
	var got []string
	if c.Conditions != nil {
		for _, child := range c.Conditions.Children {
			got = append(got, child.Text)
		}
	}
	if !slices.Equal(got, []string{want}) {
		t.Errorf("campaign %d: conditions %q, want %q", id, got, want)
	}
}

// newBriefWorks checks that the process goes on as before.
func newBriefWorks(t *testing.T, base string) {
	t.Helper()
	id := post(t, base, everyone)
	if c := reaches(t, base, id, "ready"); c.Conditions == nil || c.Conditions.Text != "Herkes" {
		t.Errorf("a new brief: %+v", c.Conditions)
	}
}

// tryAgain ends the attempt of campaign id and starts a new one.
func tryAgain(t *testing.T, observer *pgxpool.Pool, base string, id int64) {
	t.Helper()
	_, err := observer.Exec(context.Background(), "UPDATE campaigns SET attempt_ends_at = steady_now() WHERE id = $1", id)
	if err != nil {
		t.Fatal(err) // instead of 70 s
	}
	reaches(t, base, id, "interrupted")
	status, body := request(t, "POST", fmt.Sprintf("%s/api/campaigns/%d/segment", base, id), "")
	if status != 202 {
		t.Fatalf("try again: %d %s", status, body)
	}
}

func TestLoginOfTheProcessWhoseWriteNeverArrives(t *testing.T) {
	dbtest.LockAppRole(t)
	l := logged(t)
	observer, p, base, model, id := lost(t)
	caught := p.catch(inResult, false)
	model.release <- struct{}{}
	h := wait(t, caught)
	h.client.Close()
	h.server.Close() // the message is gone for good
	l.await(t, fmt.Sprintf("campaign %d: finish campaign %d:", id, id))

	want := izmir + "|preparing|no rule||1"
	if _, got := row(t, observer, id); got != want {
		t.Errorf("stored %q, want %q", got, want)
	}
	reaches(t, base, id, "preparing")
	newBriefWorks(t, base)
	model.release <- struct{}{}
	tryAgain(t, observer, base, id)
	ownConditions(t, base, id, "Şehir: İzmir")
}

func TestLoginOfTheProcessWhoseAnswerToAWriteIsLost(t *testing.T) {
	dbtest.LockAppRole(t)
	l := logged(t)
	observer, p, base, model, id := lost(t)
	caught := p.catch(inResult, true)
	model.release <- struct{}{}
	h := wait(t, caught)
	if n := h.updated(t); n != "1" {
		t.Fatalf("the write changed %s rows, want 1", n)
	}
	h.client.Close() // the answer never comes
	l.await(t, fmt.Sprintf("campaign %d: finish campaign %d:", id, id))

	ownConditions(t, base, id, "Şehir: İzmir")
	version, content := row(t, observer, id)
	// The same write once more, as a repeated message would be.
	h.deliver(t)
	if n := h.updated(t); n != "0" {
		t.Errorf("the repeated write changed %s rows, want 0", n)
	}
	if v, c := row(t, observer, id); v != version || c != content {
		t.Errorf("the campaign was written again: %q, was %q", c, content)
	}
	status, body := request(t, "POST", fmt.Sprintf("%s/api/campaigns/%d/segment", base, id), "")
	if status != 409 {
		t.Errorf("a new attempt of a ready campaign: %d %s", status, body)
	}
	newBriefWorks(t, base)
}

// The write of a first attempt arrives when a second one is running, and again
// when that one is done.
func TestLoginOfTheProcessWhoseWriteArrivesLate(t *testing.T) {
	dbtest.LockAppRole(t)
	l := logged(t)
	observer, direct := environment(t)
	p, getenv := proxied(t, direct)
	release := make(chan struct{})
	var asked atomic.Int32
	propose := func(city string) llm.Response {
		input := `{"everyone":false,"items":[{"id":"g","parent":null,"connective":"and"},` +
			`{"id":"c","parent":"g","field":"city","operator":"in","cities":["` + city + `"]}]}`
		return llm.Response{Calls: []llm.ToolCall{{ID: "1", Name: composer.ProposeSegment, Input: json.RawMessage(input)}}}
	}
	caught := p.catch(inResult, false)
	base, _ := serving(t, getenv, answering(func(ctx context.Context) (llm.Response, error) {
		if asked.Add(1) == 1 {
			return propose("Van"), nil
		}
		select {
		case <-release:
			return propose("İzmir"), nil
		case <-ctx.Done():
			return llm.Response{}, ctx.Err()
		}
	}))
	id := post(t, base, izmir)
	h := wait(t, caught)
	h.client.Close() // the process takes the write for lost
	l.await(t, fmt.Sprintf("campaign %d: finish campaign %d:", id, id))

	tryAgain(t, observer, base, id)
	version, content := row(t, observer, id)
	h.deliver(t)
	if n := h.updated(t); n != "0" {
		t.Errorf("the late write changed %s rows during the second attempt", n)
	}
	if v, c := row(t, observer, id); v != version || c != content {
		t.Errorf("the second attempt was overwritten: %q, was %q", c, content)
	}
	close(release)
	ownConditions(t, base, id, "Şehir: İzmir")
	version, content = row(t, observer, id)
	h.deliver(t)
	if n := h.updated(t); n != "0" {
		t.Errorf("the late write changed %s rows after the second attempt", n)
	}
	if v, c := row(t, observer, id); v != version || c != content {
		t.Errorf("the result was overwritten: %q, was %q", c, content)
	}
}

// answering is an LLM made of a function.
type answering func(context.Context) (llm.Response, error)

func (f answering) Respond(ctx context.Context, _ llm.Request) (llm.Response, error) { return f(ctx) }

func TestLoginOfTheProcessThatLosesEveryConnection(t *testing.T) {
	dbtest.LockAppRole(t)
	l := logged(t)
	observer, p, base, model, id := lost(t)

	p.setDown(true)
	for path, want := range map[string]int{"/healthz": 200, "/readyz": 503, "/api/campaigns": 500} {
		if status, body := request(t, "GET", base+path, ""); status != want {
			t.Errorf("without a database %s = %d %s, want %d", path, status, body, want)
		}
	}
	if status, body := request(t, "POST", base+"/api/campaigns", `{"brief":"`+everyone+`"}`); status != 500 ||
		!strings.Contains(body, "Kampanyanın kaydedilip kaydedilmediği bilinmiyor; listeye bakın.") {
		t.Errorf("a brief without a database: %d %s", status, body)
	}
	model.release <- struct{}{}
	l.await(t, fmt.Sprintf("campaign %d: finish campaign %d:", id, id))

	p.setDown(false)
	// A connection of the pool that was cut may fail once more before it is replaced.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		status, body := request(t, "GET", base+"/api/campaigns", "")
		if status == 200 {
			break
		}
		t.Logf("after the database is back: %d %s", status, body)
		if time.Now().After(deadline) {
			t.Fatal("the process does not find its database again")
		}
	}
	var campaigns int
	if err := observer.QueryRow(context.Background(), "SELECT count(*) FROM campaigns").Scan(&campaigns); err != nil {
		t.Fatal(err)
	}
	want := izmir + "|preparing|no rule||1"
	if _, got := row(t, observer, id); got != want || campaigns != 1 {
		t.Errorf("stored %d campaigns, the first %q, want one as %q", campaigns, got, want)
	}
	newBriefWorks(t, base)
	model.release <- struct{}{}
	tryAgain(t, observer, base, id)
	ownConditions(t, base, id, "Şehir: İzmir")
}
