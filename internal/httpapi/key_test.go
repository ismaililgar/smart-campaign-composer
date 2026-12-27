package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/httpapi"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/mockllm"
)

// Row 46: one key, one campaign.

const (
	key      = "7d9a3f2e-1b4c-4a8d-9e6f-0c5b2a1d8e47"
	otherKey = "11111111-2222-4333-8444-555555555555"
	reused   = "Bu istek anahtarı başka bir brief için kullanılmış."
	badKey   = "İstek anahtarı geçersiz."
)

type posted struct {
	Status int
	ID     int64
	Error  string
}

// postKeyed sends brief with a header Idempotency-Key for each of keys. It may
// be called from any goroutine.
func (s site) postKeyed(brief string, keys ...string) posted {
	body, _ := json.Marshal(map[string]string{"brief": brief})
	req := httptest.NewRequest("POST", "/api/campaigns", strings.NewReader(string(body)))
	for _, k := range keys {
		req.Header.Add("Idempotency-Key", k)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	got := posted{Status: rec.Code}
	json.Unmarshal(rec.Body.Bytes(), &got)
	return got
}

// attempts is the number of campaigns and of attempts started for them.
func (s site) attempts(t *testing.T) (campaigns, attempts int) {
	t.Helper()
	err := s.owner.QueryRow(context.Background(), "SELECT count(*), coalesce(sum(attempt), 0) FROM campaigns").
		Scan(&campaigns, &attempts)
	if err != nil {
		t.Fatal(err)
	}
	return campaigns, attempts
}

func TestARepeatedRequestGivesTheFirstCampaign(t *testing.T) {
	var asked atomic.Int32
	s := newSite(t, counting(&asked))
	first := s.postKeyed("a brief", key)
	if first.Status != 201 || first.ID == 0 {
		t.Fatalf("the first time: %+v", first)
	}
	s.settled(t, first.ID)
	for name, k := range map[string]string{"the same key": key, "in capitals": strings.ToUpper(key)} {
		if got := s.postKeyed("a brief", k); got.Status != 200 || got.ID != first.ID {
			t.Errorf("%s: %+v, want 200 with %d", name, got, first.ID)
		}
	}
	s.jobs.Stop()
	if c, a := s.attempts(t); c != 1 || a != 1 || asked.Load() != 1 {
		t.Errorf("%d campaigns, %d attempts, the LLM asked %d times; want 1 each", c, a, asked.Load())
	}
}

// The requests are held until several of them are waiting to write, so that they
// overlap.
func TestTheSameRequestManyTimesAtOnce(t *testing.T) {
	for name, briefs := range map[string][]string{
		"the same brief": {"a brief"},
		"two briefs":     {"a brief", "another brief"},
	} {
		t.Run(name, func(t *testing.T) {
			const n = 20
			var asked atomic.Int32
			s := newSite(t, counting(&asked))
			ctx := context.Background()
			lock, err := s.owner.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Rollback(ctx)
			// Reading goes on, writing waits.
			if _, err := lock.Exec(ctx, "LOCK TABLE campaigns IN SHARE MODE"); err != nil {
				t.Fatal(err)
			}

			var got [n]posted
			var wg sync.WaitGroup
			for i := range n {
				wg.Go(func() { got[i] = s.postKeyed(briefs[i%len(briefs)], key) })
			}
			for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
				var waiting int
				err := s.owner.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
					WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting)
				if err != nil {
					t.Fatal(err)
				}
				if waiting >= 2 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("%d requests are waiting to write", waiting)
				}
			}
			time.Sleep(200 * time.Millisecond) // for the others to arrive
			if err := lock.Rollback(ctx); err != nil {
				t.Fatal(err)
			}
			wg.Wait()

			var id int64
			var brief string
			if c, _ := s.attempts(t); c != 1 {
				t.Fatalf("%d campaigns, want 1; answers %+v", c, got)
			}
			if err := s.owner.QueryRow(ctx, "SELECT id, brief FROM campaigns").Scan(&id, &brief); err != nil {
				t.Fatal(err)
			}
			var statuses, want []int
			for i, g := range got {
				statuses = append(statuses, g.Status)
				switch {
				case briefs[i%len(briefs)] != brief:
					want = append(want, http.StatusConflict)
					if g.Error != reused {
						t.Errorf("request %d: %+v", i, g)
					}
				default:
					want = append(want, http.StatusOK)
					if g.ID != id {
						t.Errorf("request %d: %+v, want the id %d", i, g, id)
					}
				}
			}
			want[slices.Index(want, http.StatusOK)] = http.StatusCreated
			slices.Sort(statuses)
			slices.Sort(want)
			if !slices.Equal(statuses, want) {
				t.Errorf("statuses %v, want %v", statuses, want)
			}
			s.settled(t, id)
			s.jobs.Stop()
			if c, a := s.attempts(t); c != 1 || a != 1 || asked.Load() != 1 {
				t.Errorf("%d campaigns, %d attempts, the LLM asked %d times; want 1 each", c, a, asked.Load())
			}
		})
	}
}

// In every state the first campaign is given back as it is.
func TestARepeatedRequestStartsNoNewAttempt(t *testing.T) {
	var asked atomic.Int32
	s := newSite(t, httpapi.LLM{Client: client(func(context.Context, llm.Request) (llm.Response, error) {
		asked.Add(1)
		return llm.Response{}, errors.New("no answer")
	})})
	first := s.postKeyed("a brief", key)
	s.settled(t, first.ID)
	for state, c := range map[string]struct{ state, ends, rule, message string }{
		"preparing":      {"preparing", "1", "", ""},
		"interrupted":    {"preparing", "-1", "", ""},
		"ready":          {"ready", "1", `{"version":1,"everyone":true}`, ""},
		"question":       {"question", "1", "", "Hangisi?"},
		"unsupported":    {"unsupported", "1", "", "Desteklenmiyor: yaş."},
		"not_recognized": {"not_recognized", "1", "", ""},
		"failed":         {"failed", "1", "", ""},
	} {
		s.exec(t, `UPDATE campaigns SET state = $1, attempt_ends_at = now() + make_interval(hours => $2::int),
			rule = nullif($3, '')::jsonb, message = $4`, c.state, c.ends, c.rule, c.message)
		const row = "SELECT concat_ws('|', brief, state, rule, message, attempt, attempt_ends_at) FROM campaigns"
		var before, after string
		if err := s.owner.QueryRow(context.Background(), row).Scan(&before); err != nil {
			t.Fatal(err)
		}
		got := s.postKeyed("a brief", key)
		if err := s.owner.QueryRow(context.Background(), row).Scan(&after); err != nil {
			t.Fatal(err)
		}
		if got.Status != 200 || got.ID != first.ID || after != before || s.get(t, first.ID).State != state {
			t.Errorf("%s: %+v, the campaign %q, was %q", state, got, after, before)
		}
	}
	s.jobs.Stop()
	if c, _ := s.attempts(t); c != 1 || asked.Load() != 1 {
		t.Errorf("%d campaigns, the LLM asked %d times; want 1 each", c, asked.Load())
	}
}

func TestAKeyWithAnotherBriefIsRefused(t *testing.T) {
	var asked atomic.Int32
	s := newSite(t, counting(&asked))
	first := s.postKeyed("a brief", key)
	before := s.settled(t, first.ID)
	for _, other := range []string{"another brief", "a brief ", "A brief"} {
		if got := s.postKeyed(other, key); got.Status != 409 || got.Error != reused || got.ID != 0 {
			t.Errorf("%q: %+v, want 409", other, got)
		}
	}
	s.jobs.Stop()
	if c, a := s.attempts(t); c != 1 || a != 1 || asked.Load() != 1 {
		t.Errorf("%d campaigns, %d attempts, the LLM asked %d times; want 1 each", c, a, asked.Load())
	}
	if after := s.get(t, first.ID); after.Brief != before.Brief || after.State != before.State {
		t.Errorf("the first campaign: %+v, was %+v", after, before)
	}
}

// Another key is another wish, and a request without one is stored as before.
func TestAnotherKeyOrNoKeyStoresAnotherCampaign(t *testing.T) {
	s := newSite(t, httpapi.LLM{Client: mockllm.New()})
	ids := map[int64]bool{}
	for i, keys := range [][]string{{key}, {otherKey}, {}, {}} {
		got := s.postKeyed("Herkese indirim gönder", keys...)
		if got.Status != 201 || ids[got.ID] {
			t.Fatalf("request %d: %+v, want a new campaign", i, got)
		}
		ids[got.ID] = true
		if c := s.settled(t, got.ID); c.State != "ready" {
			t.Errorf("request %d: %+v", i, c)
		}
	}
}

func TestAKeyThatIsNoUUIDStoresNothing(t *testing.T) {
	var asked atomic.Int32
	s := newSite(t, counting(&asked))
	for name, keys := range map[string][]string{
		"empty":                {""},
		"a word":               {"abc"},
		"one character short":  {key[:35]},
		"one character more":   {key + "0"},
		"not hexadecimal":      {"g" + key[1:]},
		"without hyphens":      {strings.ReplaceAll(key, "-", "")},
		"a hyphen elsewhere":   {"7d9a3f2-e1b4c-4a8d-9e6f-0c5b2a1d8e47"},
		"a digit for a hyphen": {strings.Replace(key, "-", "0", 1)},
		"in braces":            {"{" + key + "}"},
		"as a URN":             {"urn:uuid:" + key},
		"SQL":                  {"'; DROP TABLE campaigns; --"},
		"very long":            {strings.Repeat("a", 100_000)},
		"two keys":             {key, otherKey},
		"the same key twice":   {key, key},
	} {
		if got := s.postKeyed("a brief", keys...); got.Status != 400 || got.Error != badKey {
			t.Errorf("%s: %d %q, want 400 %q", name, got.Status, got.Error, badKey)
		}
	}
	if c, _ := s.attempts(t); c != 0 || asked.Load() != 0 {
		t.Errorf("%d campaigns, the LLM asked %d times; want none", c, asked.Load())
	}
}

// A refused brief does not use up its key.
func TestARefusedBriefLeavesItsKeyFree(t *testing.T) {
	s := newSite(t, httpapi.LLM{Client: mockllm.New()})
	if got := s.postKeyed("  ", key); got.Status != 400 || got.Error != "Brief boş olamaz." {
		t.Fatalf("an empty brief: %+v", got)
	}
	if got := s.postKeyed("Herkese indirim gönder", key); got.Status != 201 {
		t.Errorf("the corrected brief: %+v", got)
	}
}
