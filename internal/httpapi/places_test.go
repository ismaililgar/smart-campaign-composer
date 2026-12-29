package httpapi_test

// At most 5 pieces of work that call the LLM run at the same time.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/db"
	"campaign-composer/internal/llm"
)

const places = 5

// ends is how a held call of the LLM ends.
type ends struct {
	tool, input, text string
	err               error
	panics            bool
}

var (
	asRule     = ends{tool: composer.ProposeSegment, input: everyoneRule}
	asQuestion = ends{tool: composer.AskClarification, input: noAudience}
	asText     = ends{text: textsOf("Merhaba", "Merhaba", "Merhaba")}
)

// gate is an LLM that holds every call until it is told how it ends.
type gate struct {
	in, peak atomic.Int32
	out      chan ends
}

func (g *gate) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	n := g.in.Add(1)
	defer g.in.Add(-1)
	for p := g.peak.Load(); n > p && !g.peak.CompareAndSwap(p, n); p = g.peak.Load() {
	}
	select {
	case e := <-g.out:
		switch {
		case e.panics:
			panic("the LLM code is broken")
		case e.err != nil:
			return llm.Response{}, e.err
		case r.Output != nil:
			return llm.Response{Text: e.text}, nil
		}
		return calls(e.tool, e.input)(ctx, r)
	case <-ctx.Done():
		return llm.Response{}, ctx.Err()
	}
}

// holds waits until n calls are held.
func (g *gate) holds(t *testing.T, n int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); int(g.in.Load()) != n; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d calls of the LLM are held, want %d", g.in.Load(), n)
		}
	}
}

// release ends n held calls with e.
func (g *gate) release(t *testing.T, n int, e ends) {
	t.Helper()
	for range n {
		select {
		case g.out <- e:
		case <-time.After(10 * time.Second):
			t.Fatal("no call of the LLM waits to be released")
		}
	}
}

// prepared returns a site that makes campaigns in any state, by their brief, and
// another process on its database whose LLM is held: all its places are free.
func prepared(t *testing.T, wrap func(*db.Store) *failingStore) (setup, s site, g *gate) {
	t.Helper()
	setup = modelSite(t, &model{segment: func(_ context.Context, m firstMessage) (string, string, error) {
		switch {
		case strings.HasPrefix(m.Brief, "fail"):
			return "", "", errors.New("no")
		case strings.HasPrefix(m.Brief, "ask") && len(m.Clarifications) == 0:
			return composer.AskClarification, noAudience, nil
		}
		return composer.ProposeSegment, everyoneRule, nil
	}})
	g = &gate{out: make(chan ends)}
	if wrap == nil {
		return setup, setup.restarted(t, g, nil), g
	}
	return setup, setup.restarted(t, g, wrapping(wrap)), g
}

// work is a request that starts work, and the status when it is taken.
type work struct {
	method, path, body string
	taken              int
	id                 int64 // 0 for a new brief
}

func (s site) do(w work) *httptest.ResponseRecorder {
	return s.request(w.method, w.path, w.body, nil)
}

func newBrief(brief string) work {
	body, _ := json.Marshal(map[string]string{"brief": brief})
	return work{method: "POST", path: "/api/campaigns", body: string(body), taken: 201}
}

const oneAnswer = `{"round":1,"answers":[{"option":1}]}`

// doors are the four ways to start work, each making its n-th request.
var doors = []struct {
	name string
	make func(t *testing.T, setup site, n int) work
}{
	{"brief", func(_ *testing.T, _ site, n int) work { return newBrief(fmt.Sprintf("brief %d", n)) }},
	{"try again", func(t *testing.T, setup site, n int) work {
		id := setup.post(t, fmt.Sprintf("fail %d", n))
		setup.reaches(t, id, "failed")
		return work{"POST", fmt.Sprintf("/api/campaigns/%d/segment", id), "", 202, id}
	}},
	{"answers", func(t *testing.T, setup site, n int) work {
		id := setup.post(t, fmt.Sprintf("ask %d", n))
		setup.reaches(t, id, "question")
		return work{"POST", answersPath(id), oneAnswer, 202, id}
	}},
	{"new text", func(t *testing.T, setup site, n int) work {
		id := setup.post(t, fmt.Sprintf("ready %d", n))
		v := setup.content(t, id, "ready").Version
		return work{"POST", fmt.Sprintf("/api/campaigns/%d/content", id), fmt.Sprintf(`{"version":%d}`, v), 202, id}
	}},
}

// kept is everything of a campaign, or the number of campaigns for 0.
func (s site) kept(t *testing.T, id int64) (all string) {
	t.Helper()
	sql, args := "SELECT count(*)::text FROM campaigns", []any{}
	if id != 0 {
		sql, args = `SELECT to_jsonb(c)::text || coalesce((SELECT string_agg(to_jsonb(q)::text, ';' ORDER BY to_jsonb(q)::text)
			FROM clarifications q WHERE q.campaign_id = c.id), '') FROM campaigns c WHERE c.id = $1`, []any{id}
	}
	if err := s.owner.QueryRow(context.Background(), sql, args...).Scan(&all); err != nil {
		t.Fatal(err)
	}
	return all
}

// eventually sends w until a place is free for it.
func (s site) eventually(t *testing.T, w work) *httptest.ResponseRecorder {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		rec := s.do(w)
		if rec.Code != 429 {
			return rec
		}
		if time.Now().After(deadline) {
			t.Fatalf("no place becomes free: %s %s", w.method, w.path)
		}
	}
}

// fill takes n places with briefs and waits until their calls are held.
func (s site) fill(t *testing.T, g *gate, n int) {
	t.Helper()
	for i := range n {
		if rec := s.eventually(t, newBrief(fmt.Sprintf("filling %d", i))); rec.Code != 201 {
			t.Fatalf("brief %d of %d that fill the places: %d %s, want 201", i+1, n, rec.Code, rec.Body)
		}
	}
	g.holds(t, n)
}

// full fails unless one more brief is refused and nothing of it stored.
func (s site) full(t *testing.T, what string) {
	t.Helper()
	before := s.kept(t, 0)
	refusal(t, what+": a brief while 5 pieces of work run", s.do(newBrief("one too many")), 429)
	if after := s.kept(t, 0); after != before {
		t.Errorf("%s: %s campaigns after the refused brief, want %s", what, after, before)
	}
}

// Row 13.
func TestAtMostFivePiecesOfWorkRunAtOnce(t *testing.T) {
	t.Parallel()
	for _, only := range []int{0, 1, 2, 3, -1} {
		name := "mixed"
		if only >= 0 {
			name = doors[only].name
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			setup, s, g := prepared(t, nil)
			var all []work
			var before []string
			for n := range 40 {
				door := only
				if only < 0 {
					door = n % len(doors)
				}
				w := doors[door].make(t, setup, n)
				all = append(all, w)
				before = append(before, s.kept(t, w.id))
			}
			recs := make([]*httptest.ResponseRecorder, len(all))
			var wg sync.WaitGroup
			start := make(chan struct{})
			for i, w := range all {
				wg.Go(func() {
					<-start
					recs[i] = s.do(w)
				})
			}
			count := s.kept(t, 0)
			close(start)
			wg.Wait()

			accepted, briefs, refused := 0, 0, -1
			for i, w := range all {
				if recs[i].Code == w.taken {
					accepted++
					if w.id == 0 {
						briefs++
					}
					continue
				}
				refused = i
				refusal(t, w.path, recs[i], 429)
				if w.id != 0 && s.kept(t, w.id) != before[i] {
					t.Errorf("%s: the refused request changed %s into %s", w.path, before[i], s.kept(t, w.id))
				}
			}
			if accepted != places {
				t.Errorf("%d requests accepted, want %d", accepted, places)
			}
			g.holds(t, accepted)
			if p := g.peak.Load(); p > places {
				t.Errorf("%d calls of the LLM at once, want at most %d", p, places)
			}
			var was, is int
			fmt.Sscan(count, &was)
			fmt.Sscan(s.kept(t, 0), &is)
			if is != was+briefs {
				t.Errorf("%d campaigns stored, want the %d accepted briefs", is-was, briefs)
			}
			if refused < 0 || accepted != places {
				return
			}
			// The same request succeeds later. A held content call gets the text.
			end := asQuestion
			end.text = asText.text
			g.release(t, places, end)
			if rec := s.eventually(t, all[refused]); rec.Code != all[refused].taken {
				t.Errorf("the refused request later: %d %s", rec.Code, rec.Body)
			}
		})
	}
}

// The segment and the first text after it are one piece of work with one place.
func TestTheFirstTextKeepsThePlaceOfItsSegment(t *testing.T) {
	t.Parallel()
	for _, door := range doors[:3] {
		t.Run(door.name, func(t *testing.T) {
			t.Parallel()
			setup, s, g := prepared(t, nil)
			for n := range places {
				w := door.make(t, setup, n)
				if rec := s.do(w); rec.Code != w.taken {
					t.Fatalf("%s: %d %s", w.path, rec.Code, rec.Body)
				}
			}
			g.holds(t, places)
			g.release(t, places, asRule)
			g.holds(t, places) // the texts
			s.full(t, "while the first texts are written")
		})
	}
}

// Row 14.
func TestABriefSentAgainWhileAllPlacesAreTaken(t *testing.T) {
	t.Parallel()
	setup, s, g := prepared(t, nil)
	stored := func(brief, key string) *httptest.ResponseRecorder {
		return s.request("POST", "/api/campaigns", newBrief(brief).body, map[string]string{"Idempotency-Key": key})
	}
	const first, second = "11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222"
	rec := setup.request("POST", "/api/campaigns", newBrief("stored").body, map[string]string{"Idempotency-Key": first})
	if rec.Code != 201 {
		t.Fatalf("the first brief: %d %s", rec.Code, rec.Body)
	}
	id := strings.TrimSpace(rec.Body.String())
	s.fill(t, g, places)

	if rec := stored("stored", first); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != id {
		t.Errorf("the stored brief again while full: %d %s, want 200 with %s", rec.Code, rec.Body, id)
	}
	refusal(t, "the key with another brief while full", stored("another", first), 409)
	before := s.kept(t, 0)
	refusal(t, "a new brief with a key while full", stored("later", second), 429)
	if after := s.kept(t, 0); after != before {
		t.Errorf("%s campaigns after the refusal, want %s", after, before)
	}

	g.release(t, places, asQuestion)
	g.holds(t, 0)
	deadline := time.Now().Add(10 * time.Second)
	for rec = stored("later", second); rec.Code == 429 && time.Now().Before(deadline); rec = stored("later", second) {
		time.Sleep(10 * time.Millisecond)
	}
	if rec.Code != 201 {
		t.Errorf("the refused brief once a place is free: %d %s, want 201", rec.Code, rec.Body)
	}
	if again := stored("later", second); again.Code != 200 || again.Body.String() != rec.Body.String() {
		t.Errorf("and once more: %d %s, want 200 with %s", again.Code, again.Body, rec.Body)
	}
	var n int
	if err := s.owner.QueryRow(context.Background(), "SELECT count(*) FROM campaigns WHERE brief = 'later'").Scan(&n); err != nil || n != 1 {
		t.Errorf("%d campaigns of the refused brief, %v, want 1", n, err)
	}
}

// Row 14: one brief many times at once for the last place.
func TestOneBriefManyTimesAtOnceForTheLastPlace(t *testing.T) {
	t.Parallel()
	_, s, g := prepared(t, nil)
	s.fill(t, g, places-1)
	header := map[string]string{"Idempotency-Key": "33333333-3333-3333-3333-333333333333"}
	var created atomic.Int32
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() {
			switch rec := s.request("POST", "/api/campaigns", newBrief("once").body, header); rec.Code {
			case 201:
				created.Add(1)
			case 200, 429:
			default:
				t.Errorf("the same brief: %d %s", rec.Code, rec.Body)
			}
		})
	}
	wg.Wait()
	if n := created.Load(); n != 1 || s.kept(t, 0) != fmt.Sprint(places) {
		t.Errorf("%d times 201 and %s campaigns, want 1 and %d", n, s.kept(t, 0), places)
	}
	g.holds(t, places)
	s.full(t, "after one brief many times")
}

// The answer to stored answers was lost: they come again and are not refused.
func TestAnswersSentAgainWhileAllPlacesAreTaken(t *testing.T) {
	t.Parallel()
	setup, s, g := prepared(t, nil)
	w := doors[2].make(t, setup, 0)
	if rec := setup.do(w); rec.Code != 202 {
		t.Fatalf("answers: %d %s", rec.Code, rec.Body)
	}
	setup.content(t, w.id, "ready")
	s.fill(t, g, places)
	before := s.kept(t, w.id)
	if rec := s.do(w); rec.Code != 200 {
		t.Errorf("the stored answers again while full: %d %s, want 200", rec.Code, rec.Body)
	}
	w.body = `{"round":1,"answers":[{"option":2}]}`
	refusal(t, "other answers while full", s.do(w), 409)
	if after := s.kept(t, w.id); after != before {
		t.Errorf("the campaign changed from %s to %s", before, after)
	}
	s.full(t, "after answers that were sent again")
}
