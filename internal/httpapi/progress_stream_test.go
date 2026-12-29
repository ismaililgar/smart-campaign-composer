package httpapi_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/db"
	"campaign-composer/internal/httpapi"
)

type countedStore struct {
	*db.Store
	reads atomic.Int32
}

func (c *countedStore) Campaign(ctx context.Context, id int64) (db.Campaign, error) {
	c.reads.Add(1)
	return c.Store.Campaign(ctx, id)
}

// watched is a site on a real port whose reads of a campaign are counted.
type watched struct {
	site
	url   string
	store *countedStore
}

func newWatched(t *testing.T) (watched, int64) {
	t.Helper()
	first := newSite(t, fixedTexts("Merhaba {{first_name}}"))
	id := first.approved(t)
	w := watched{store: &countedStore{}}
	w.site = first.restarted(t, nil, func(store *db.Store) httpapi.CampaignStore {
		w.store.Store = store
		return w.store
	})
	server := httptest.NewServer(w.handler)
	w.url = server.URL
	t.Cleanup(func() {
		server.CloseClientConnections()
		server.Close()
	})
	return w, id
}

// watch opens the stream of the progress of a campaign.
func (w watched) watch(t *testing.T, id int64) reading {
	t.Helper()
	ctx, leave := context.WithCancel(context.Background())
	t.Cleanup(leave)
	request, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/api/campaigns/%d/progress", w.url, id), nil)
	if err != nil {
		t.Fatal(err)
	}
	stuck := time.AfterFunc(5*time.Second, leave)
	response, err := http.DefaultClient.Do(request)
	if err != nil || !stuck.Stop() {
		t.Fatalf("progress of %d: no answer: %v", id, err)
	}
	h := response.Header
	if response.StatusCode != 200 || h.Get("Content-Type") != "text/event-stream" || h.Get("Cache-Control") != "no-store" {
		response.Body.Close()
		t.Fatalf("progress of %d: %d %q %q", id, response.StatusCode, h.Get("Content-Type"), h.Get("Cache-Control"))
	}
	r := reading{make(chan event, 100), leave}
	go func() {
		defer close(r.events)
		defer response.Body.Close()
		var e event
		for lines := bufio.NewScanner(response.Body); lines.Scan(); {
			switch name, value, _ := strings.Cut(lines.Text(), ": "); name {
			case "event":
				e.kind = value
			case "data":
				e.data += value
			case "":
				r.events <- e
				e = event{}
			}
		}
	}()
	return r
}

type summary struct {
	StateText string          `json:"state_text"`
	Progress  json.RawMessage `json:"progress"`
	ByChannel json.RawMessage `json:"by_channel"`
}

// summary returns the next event, which has to be one.
func (r reading) summary(t *testing.T) (s summary) {
	t.Helper()
	select {
	case e, open := <-r.events:
		if !open || e.kind != "progress" || json.Unmarshal([]byte(e.data), &s) != nil {
			t.Fatalf("event %+v (open %v), want a summary", e, open)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the stream says nothing")
	}
	return s
}

// is fails unless s is what the campaign says when it is read.
func (w watched) is(t *testing.T, s summary, id int64, text string) {
	t.Helper()
	var c summary
	w.send(t, "GET", fmt.Sprintf("/api/campaigns/%d", id), "", 200, &c)
	if s.StateText != text || c.StateText != text || len(s.Progress) == 0 || len(s.ByChannel) == 0 ||
		string(s.Progress) != string(c.Progress) || string(s.ByChannel) != string(c.ByChannel) {
		t.Errorf("the stream says %s %s %s, the campaign %s %s %s, want %s", s.StateText, s.Progress, s.ByChannel,
			c.StateText, c.Progress, c.ByChannel, text)
	}
}

// Row 1: a full summary at once, whenever the reader comes, then one a second.
func TestTheProgressIsSentAtOnceAndThenEverySecond(t *testing.T) {
	w, id := newWatched(t)
	early := w.watch(t, id)
	w.is(t, early.summary(t), id, "Gönderiliyor")
	start := time.Now()
	for range 2 {
		early.summary(t)
	}
	if took := time.Since(start); took < 1500*time.Millisecond || took > 4*time.Second {
		t.Errorf("two more summaries after %v, want about 2 s", took)
	}
	early.leave()

	// What happened while nobody was looking is in the first summary.
	w.exec(t, "UPDATE messages SET state = 'sending'")
	w.exec(t, "UPDATE messages SET state = 'sent' WHERE channel = 'sms'")
	again := w.watch(t, id)
	late := w.watch(t, id)
	w.is(t, again.summary(t), id, "Gönderiliyor")
	w.is(t, late.summary(t), id, "Gönderiliyor")

	// Row 4: the last message ends the stream, after the last summary.
	w.exec(t, "UPDATE messages SET state = 'uncertain' WHERE channel = 'email'")
	for _, r := range []reading{again, late, w.watch(t, id)} {
		var last summary
		ending := time.Now()
		for {
			if time.Since(ending) > 10*time.Second {
				t.Fatal("the stream goes on after the last message")
			}
			e, _, open := r.event(t)
			if open && e.kind == "progress" {
				if err := json.Unmarshal([]byte(e.data), &last); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if !open || e != (event{"end", "{}"}) {
				t.Fatalf("event %+v (open %v), want the end", e, open)
			}
			break
		}
		w.is(t, last, id, "Tamamlandı")
		if e, _, open := r.event(t); open {
			t.Errorf("after the end: %+v", e)
		}
	}
}

// Row 5.
func TestThereIsNoProgressToWatchWithoutAnApproval(t *testing.T) {
	s := newSite(t, fixedTexts("Merhaba {{first_name}}"))
	id, _ := s.ready(t, "Herkese indirim gönder")
	for path, want := range map[string]int{
		fmt.Sprintf("/api/campaigns/%d/progress", id): 409,
		"/api/campaigns/999/progress":                 404,
		"/api/campaigns/x/progress":                   404,
	} {
		rec := s.request("GET", path, "", nil)
		var body struct{ Error string }
		if err := json.Unmarshal(rec.Body.Bytes(), &body); rec.Code != want || err != nil || body.Error == "" ||
			rec.Header().Get("Content-Type") != "application/json" || body.Error == "Böyle bir uç nokta yok." {
			t.Errorf("%s = %d %q %s, want %d and why", path, rec.Code, rec.Header().Get("Content-Type"), rec.Body, want)
		}
	}
}

// Row 4: a browser that leaves takes its reads of the database with it.
func TestAReaderOfTheProgressThatLeavesLeavesNothingBehind(t *testing.T) {
	w, id := newWatched(t)
	var readers []reading
	for range 5 {
		r := w.watch(t, id)
		r.summary(t)
		readers = append(readers, r)
	}
	for _, r := range readers {
		r.leave()
	}
	time.Sleep(500 * time.Millisecond) // a read that had begun
	before := w.store.reads.Load()
	time.Sleep(2500 * time.Millisecond)
	if after := w.store.reads.Load(); before < 5 || after != before {
		t.Errorf("%d reads, and %d more after all have left", before, after-before)
	}
}

// Row 4: numbers that cannot be read are not told as the end, and no old ones
// are sent again.
func TestTheProgressStopsWhenTheDatabaseFails(t *testing.T) {
	for name, fail := range map[string]func(t *testing.T, w watched){
		"it refuses": func(t *testing.T, w watched) { w.exec(t, "REVOKE SELECT ON messages FROM campaign_app") },
		"it stands still": func(t *testing.T, w watched) {
			ctx := context.Background()
			tx, err := w.owner.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { tx.Rollback(ctx) })
			if _, err := tx.Exec(ctx, "LOCK TABLE messages IN ACCESS EXCLUSIVE MODE"); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, id := newWatched(t)
			r := w.watch(t, id)
			r.summary(t)
			fail(t, w)
			start := time.Now()
			for deadline := time.After(12 * time.Second); ; {
				select {
				case e, open := <-r.events:
					if open && e.kind != "progress" {
						t.Fatalf("event %+v", e)
					}
					if open {
						continue // on its way before the failure
					}
				case <-deadline:
					t.Fatal("the stream stays open")
				}
				break
			}
			if took := time.Since(start); took > 8*time.Second {
				t.Errorf("it ended after %v", took)
			}
		})
	}
}

// Row 4: the page asks again after a stream without an end.
func TestTheEndOfTheProcessIsNotTheEndOfTheCampaign(t *testing.T) {
	w, id := newWatched(t)
	r := w.watch(t, id)
	r.summary(t)
	w.jobs.EndStreams()
	start := time.Now()
	for {
		e, _, open := r.event(t)
		if !open {
			break
		}
		if e.kind != "progress" || time.Since(start) > 3*time.Second {
			t.Fatalf("event %+v after %v", e, time.Since(start))
		}
	}
	if took := time.Since(start); took > 500*time.Millisecond {
		t.Errorf("the stream ended after %v", took)
	}
}
