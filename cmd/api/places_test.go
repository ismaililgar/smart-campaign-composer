package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/db/dbtest"
)

// heldAPI answers as fakeAPI does, but only once open is closed. It counts the
// requests as the API sees them.
type heldAPI struct {
	fakeAPI
	now, peak, total atomic.Int32
	open             chan struct{}
}

func (h *heldAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.total.Add(1)
	n := h.now.Add(1)
	defer h.now.Add(-1)
	for p := h.peak.Load(); n > p && !h.peak.CompareAndSwap(p, n); p = h.peak.Load() {
	}
	select {
	case <-h.open:
		h.fakeAPI.ServeHTTP(w, r)
	case <-r.Context().Done():
	}
}

// The limit as the API of Claude sees it: 40 briefs at the same time through the
// real process are 5 requests, and the other 35 are told so and not stored.
func TestLoginOfTheProcessAsksClaudeForFiveBriefsAtOnce(t *testing.T) {
	dbtest.LockAppRole(t)
	observer, getenv := environment(t)
	api := &heldAPI{fakeAPI: fakeAPI{modes: map[bool]string{}}, open: make(chan struct{})}
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	base, _ := processOf(t, with(getenv, map[string]string{"ANTHROPIC_API_KEY": apiSecret, "LLM_BASE_URL": server.URL}))

	const n, limit = 40, 5
	send := func(i int) (int, string) {
		body, _ := json.Marshal(map[string]string{"brief": fmt.Sprintf("Herkese %%%d indirim gönder", i+1)})
		return request(t, "POST", base+"/api/campaigns", string(body))
	}
	var statuses [n]int
	var bodies [n]string
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			statuses[i], bodies[i] = send(i)
		})
	}
	close(start)
	wg.Wait()

	var ids []int64
	refused := -1
	for i := range n {
		switch statuses[i] {
		case 201:
			var c struct{ ID int64 }
			decode(t, bodies[i], &c)
			ids = append(ids, c.ID)
		case 429:
			refused = i
			if !strings.Contains(bodies[i], "Şu anda çok sayıda kampanya hazırlanıyor") {
				t.Errorf("the refusal does not say why: %s", bodies[i])
			}
		default:
			t.Errorf("brief %d: %d %s", i, statuses[i], bodies[i])
		}
	}
	if len(ids) != limit {
		t.Errorf("%d briefs accepted, want %d", len(ids), limit)
	}
	var stored int
	if err := observer.QueryRow(t.Context(), "SELECT count(*) FROM campaigns").Scan(&stored); err != nil || stored != limit {
		t.Errorf("%d campaigns stored, %v; want %d", stored, err, limit)
	}
	for deadline := time.Now().Add(10 * time.Second); api.now.Load() < limit && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(500 * time.Millisecond) // for one too many
	if now, total := api.now.Load(), api.total.Load(); now != limit || total != limit {
		t.Errorf("%d requests at the API now and %d in all, want %d", now, total, limit)
	}

	close(api.open)
	for _, id := range ids {
		writtenByClaude(t, settled(t, base, id))
	}
	if refused >= 0 {
		// A place is given back just after the result is stored.
		status, body := 0, ""
		for deadline := time.Now().Add(5 * time.Second); status != 201 && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			status, body = send(refused)
		}
		var c struct{ ID int64 }
		if status != 201 {
			t.Fatalf("a refused brief sent again later: %d %s", status, body)
		}
		decode(t, body, &c)
		writtenByClaude(t, settled(t, base, c.ID))
	}
	if p := api.peak.Load(); p > limit {
		t.Errorf("%d requests at the API at once, want at most %d", p, limit)
	}
}
