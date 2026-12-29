package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
)

// Row 52: the database stores, its answer is lost and the process goes on.

// answers are the two ways an answer is lost: the connection is cut, or it
// stays open and silent until the time limit of the query ends it.
var answers = map[string]bool{"cut": true, "silent": false}

type reply struct {
	status int
	body   string
	took   time.Duration
}

// posting sends a POST in the background.
func posting(url, body, key string) <-chan reply {
	done := make(chan reply, 1)
	go func() {
		start := time.Now()
		req, err := http.NewRequest("POST", url, strings.NewReader(body))
		if err != nil {
			done <- reply{body: err.Error()}
			return
		}
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		response, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
		if err != nil {
			done <- reply{body: err.Error()}
			return
		}
		defer response.Body.Close()
		read, _ := io.ReadAll(response.Body)
		done <- reply{response.StatusCode, strings.TrimSpace(string(read)), time.Since(start)}
	}()
	return done
}

// lose takes the answer away and returns what the request got.
func lose(t *testing.T, h *held, cut bool, done <-chan reply, message string) {
	t.Helper()
	if cut {
		h.client.Close()
	}
	got := <-done
	// pgx waits for the end of a connection it gave up, so the silence ends here.
	h.client.Close()
	if got.status != 500 || got.body != `{"error":"`+message+`"}` {
		t.Errorf("got %d %s, want 500 %q", got.status, got.body, message)
	}
	// A silent connection is given up at the limit of the query, 5 s.
	if !cut && (got.took < 4*time.Second || got.took > 8*time.Second) {
		t.Errorf("answered after %v, want about 5 s", got.took)
	}
}

// stored waits until the single campaign has attempt and state.
func stored(t *testing.T, observer *pgxpool.Pool, attempt int, state string) (id int64) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var campaigns int
		err := observer.QueryRow(context.Background(), `SELECT id, (SELECT count(*) FROM campaigns)
			FROM campaigns WHERE attempt = $1 AND state = $2`, attempt, state).Scan(&id, &campaigns)
		if err == nil {
			if campaigns != 1 {
				t.Fatalf("%d campaigns, want 1", campaigns)
			}
			return id
		}
		if time.Now().After(deadline) {
			t.Fatalf("no campaign at attempt %d in %s: %v", attempt, state, err)
		}
	}
}

func TestLoginOfTheProcessThatLosesTheAnswerToABrief(t *testing.T) {
	t.Parallel()
	for name, cut := range answers {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dbtest.ShareAppRole(t)
			observer, direct := environment(t)
			p, getenv := proxied(t, direct)
			var asked atomic.Int32
			base, _ := serving(t, getenv, counted{&asked})
			const key = "7d9a3f2e-1b4c-4a8d-9e6f-0c5b2a1d8e47"
			const body = `{"brief":"` + izmir + `"}`

			caught := p.catch("İzmir", true)
			done := posting(base+"/api/campaigns", body, key)
			h := wait(t, caught)
			id := stored(t, observer, 1, "preparing")
			lose(t, h, cut, done, "Kampanyanın kaydedilip kaydedilmediği bilinmiyor; listeye bakın.")

			again := <-posting(base+"/api/campaigns", body, key)
			if again.status != 200 || again.body != fmt.Sprintf(`{"id":%d}`, id) {
				t.Fatalf("the same request again: %d %s, want 200 with %d", again.status, again.body, id)
			}
			stored(t, observer, 1, "preparing")
			if n := asked.Load(); n != 0 {
				t.Errorf("the LLM was asked %d times before an attempt ran", n)
			}
			tryAgain(t, observer, base, id)
			ownConditions(t, base, id, "Şehir: İzmir")
			if n := asked.Load(); n != 1 {
				t.Errorf("the LLM was asked %d times for one attempt that ran", n)
			}
			newBriefWorks(t, base)
		})
	}
}

// failsFirst is an LLM that fails once and then is the mock.
type failsFirst struct{ asked *atomic.Int32 }

func (f failsFirst) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	if r.Output == nil && f.asked.Add(1) == 1 { // not the content call
		return llm.Response{}, errors.New("no answer")
	}
	return mockllm.New().Respond(ctx, r)
}

func TestLoginOfTheProcessThatLosesTheAnswerToTryAgain(t *testing.T) {
	t.Parallel()
	for name, cut := range answers {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dbtest.ShareAppRole(t)
			observer, direct := environment(t)
			p, getenv := proxied(t, direct)
			var asked atomic.Int32
			base, _ := serving(t, getenv, failsFirst{&asked})
			id := post(t, base, izmir)
			reaches(t, base, id, "failed")
			retry := fmt.Sprintf("%s/api/campaigns/%d/segment", base, id)

			// The only parameter of the claim is the id, 8 bytes long.
			param := binary.BigEndian.AppendUint64([]byte{0, 0, 0, 8}, uint64(id))
			caught := p.catch(string(param), true)
			done := posting(retry, "", "")
			h := wait(t, caught)
			if n := h.updated(t); n != "1" {
				t.Fatalf("the claim changed %s rows, want 1", n)
			}
			stored(t, observer, 2, "preparing")
			lose(t, h, cut, done, "Yeni denemenin başlayıp başlamadığı bilinmiyor; kampanyanın durumuna bakın.")

			if again := <-posting(retry, "", ""); again.status != 409 {
				t.Errorf("again while the attempt runs: %d %s, want 409", again.status, again.body)
			}
			stored(t, observer, 2, "preparing")
			if n := asked.Load(); n != 1 {
				t.Errorf("the LLM was asked %d times, want only for the first attempt", n)
			}
			tryAgain(t, observer, base, id)
			ownConditions(t, base, id, "Şehir: İzmir")
			stored(t, observer, 3, "ready")
			if n := asked.Load(); n != 2 {
				t.Errorf("the LLM was asked %d times for two attempts that ran", n)
			}
			newBriefWorks(t, base)
		})
	}
}
