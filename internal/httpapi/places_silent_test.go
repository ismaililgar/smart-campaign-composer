package httpapi_test

// A database that does not answer is not "many campaigns".

import (
	"context"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/db"
	"campaign-composer/internal/httpapi"
)

const unavailable = "Şu anda geçici bir sorun var; biraz sonra yeniden deneyin."

// hangingStore is a store whose starts stand still once told to, also beyond the
// end of their context. Released, they fail.
type hangingStore struct {
	*db.Store
	on      atomic.Bool
	entered chan struct{}
	release chan struct{}
}

func (h *hangingStore) hang() bool {
	if !h.on.Load() {
		return false
	}
	h.entered <- struct{}{}
	<-h.release
	return true
}

func (h *hangingStore) CreateCampaignOnce(ctx context.Context, brief, key string) (db.Campaign, bool, error) {
	if h.hang() {
		return db.Campaign{}, false, errStore
	}
	return h.Store.CreateCampaignOnce(ctx, brief, key)
}

func (h *hangingStore) ClaimAttempt(ctx context.Context, id int64) (db.Campaign, error) {
	if h.hang() {
		return db.Campaign{}, errStore
	}
	return h.Store.ClaimAttempt(ctx, id)
}

func (h *hangingStore) AnswerQuestions(ctx context.Context, id int64, round int, a []db.Answer) (db.Campaign, bool, error) {
	if h.hang() {
		return db.Campaign{}, false, errStore
	}
	return h.Store.AnswerQuestions(ctx, id, round, a)
}

func (h *hangingStore) ClaimContent(ctx context.Context, id int64, version int) (db.Campaign, error) {
	if h.hang() {
		return db.Campaign{}, errStore
	}
	return h.Store.ClaimContent(ctx, id, version)
}

// later sends w in the background.
func (s site) later(w work, headers map[string]string) <-chan *httptest.ResponseRecorder {
	answer := make(chan *httptest.ResponseRecorder, 1)
	go func() { answer <- s.request(w.method, w.path, w.body, headers) }()
	return answer
}

func await(t *testing.T, what string, answer <-chan *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	t.Helper()
	select {
	case rec := <-answer:
		return rec
	case <-time.After(20 * time.Second):
		t.Fatalf("%s: no answer", what)
		return nil
	}
}

func saysUnavailable(t *testing.T, what string, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != 503 || errorIn(rec) != unavailable {
		t.Errorf("%s: %d %q, want 503 %q", what, rec.Code, errorIn(rec), unavailable)
	}
}

// lockCampaigns stops every read and write of the campaigns until the returned
// function is called.
func (s site) lockCampaigns(t *testing.T) func() {
	t.Helper()
	ctx := context.Background()
	tx, err := s.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	unlock := func() { _ = tx.Rollback(ctx) }
	t.Cleanup(unlock)
	if _, err := tx.Exec(ctx, "LOCK TABLE campaigns IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	return unlock
}

// Five requests hang while they store their start, so no work runs.
func TestAStartThatHangsIsNotManyCampaigns(t *testing.T) {
	t.Parallel()
	for _, door := range doors {
		t.Run(door.name, func(t *testing.T) {
			t.Parallel()
			setup, _, g := prepared(t, nil)
			store := &hangingStore{entered: make(chan struct{}, 2*places), release: make(chan struct{})}
			s := setup.restarted(t, g, func(real *db.Store) httpapi.CampaignStore {
				store.Store = real
				return store
			})
			release := sync.OnceFunc(func() { close(store.release) })
			t.Cleanup(release)
			var all []work
			for n := range places + 1 {
				all = append(all, door.make(t, setup, n))
			}
			store.on.Store(true)
			var hung []<-chan *httptest.ResponseRecorder
			for _, w := range all[:places] {
				hung = append(hung, s.later(w, nil))
			}
			for range places {
				select {
				case <-store.entered:
				case <-time.After(10 * time.Second):
					t.Fatal("5 requests do not reach the start")
				}
			}
			began := time.Now()
			rec := await(t, "the sixth request", s.later(all[places], nil))
			took := time.Since(began)
			saysUnavailable(t, "the sixth request", rec)
			if took < 4*time.Second || took > 8*time.Second {
				t.Errorf("the sixth request was answered after %s, want about 5 s", took)
			}
			store.on.Store(false)
			release()
			for _, answer := range hung {
				await(t, "a hung request", answer)
			}
			g.holds(t, 0)
			s.fill(t, g, places)
			s.full(t, "after the starts that hung")
		})
	}
}

// All places are taken by work, and what became of the request cannot be read.
func TestAReadThatFailsWithNoPlaceFreeIsNotManyCampaigns(t *testing.T) {
	t.Parallel()
	for name, broken := range map[string]func(*testing.T, site) (mend func()){
		"the read fails": func(t *testing.T, s site) func() {
			s.exec(t, "REVOKE SELECT ON campaigns FROM campaign_app")
			return func() { s.exec(t, "GRANT SELECT ON campaigns TO campaign_app") }
		},
		"the read does not answer": func(t *testing.T, s site) func() { return s.lockCampaigns(t) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			setup, s, g := prepared(t, nil)
			all := map[string]work{}
			for i, d := range doors {
				all[d.name] = d.make(t, setup, i)
			}
			s.fill(t, g, places)
			before := map[string]string{}
			for door, w := range all {
				before[door] = s.kept(t, w.id)
			}

			mend := broken(t, s)
			answers := map[string]<-chan *httptest.ResponseRecorder{}
			for door, w := range all {
				var headers map[string]string
				if door == "brief" {
					headers = map[string]string{"Idempotency-Key": "55555555-5555-5555-5555-555555555555"}
				}
				answers[door] = s.later(w, headers)
			}
			// A brief without a key needs no read.
			bare := s.later(newBrief("without a key"), nil)
			for door, answer := range answers {
				saysUnavailable(t, door, await(t, door, answer))
			}
			refusal(t, "a brief without a key", await(t, "a brief without a key", bare), 429)
			mend()

			for door, w := range all {
				if is := s.kept(t, w.id); is != before[door] {
					t.Errorf("%s: changed %s into %s", door, before[door], is)
				}
			}
			g.holds(t, places)
		})
	}
}

// Row 13, through real statements: 40 requests while the campaigns are locked
// for longer than a request waits for a place.
func TestALockedTableIsNotManyCampaigns(t *testing.T) {
	t.Parallel()
	setup, s, g := prepared(t, nil)
	var all []work
	for n := range 40 {
		all = append(all, doors[n%len(doors)].make(t, setup, n))
	}
	before := make([]string, len(all))
	for i, w := range all {
		before[i] = s.kept(t, w.id)
	}

	unlock := s.lockCampaigns(t)
	began := time.Now()
	var answers []<-chan *httptest.ResponseRecorder
	for _, w := range all {
		answers = append(answers, s.later(w, nil))
	}
	recs := make([]*httptest.ResponseRecorder, len(all))
	for i, answer := range answers {
		recs[i] = await(t, all[i].path, answer)
	}
	time.Sleep(time.Until(began.Add(6 * time.Second)))
	unlock()

	count := map[int]int{}
	for i, rec := range recs {
		count[rec.Code]++
		// One line for each status that must not be.
		wrong := rec.Code != 500 && rec.Code != 503 || strings.Contains(rec.Body.String(), "çok sayıda kampanya")
		if wrong && count[rec.Code] == 1 {
			t.Errorf("POST %s: %d %s, want 500 or 503", all[i].path, rec.Code, rec.Body)
		}
	}
	if t.Failed() {
		t.Logf("statuses: 429 %d, 500 %d, 503 %d", count[429], count[500], count[503])
	}
	for i, w := range all {
		if is := s.kept(t, w.id); is != before[i] {
			t.Errorf("%s: changed %s into %s", w.path, before[i], is)
		}
	}
	g.holds(t, 0)
	s.fill(t, g, places)
	s.full(t, "after the lock")
}
