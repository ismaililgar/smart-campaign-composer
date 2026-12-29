package httpapi_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
	"campaign-composer/internal/httpapi"
)

// failingStore is a store whose writes fail once told to.
type failingStore struct {
	*db.Store
	fails *atomic.Value // the name of the method that fails
}

var errStore = errors.New("the database is away")

func (f *failingStore) fail(method string) bool { return f.fails.Load() == method }

func (f *failingStore) CreateCampaignOnce(ctx context.Context, brief, key string) (db.Campaign, bool, error) {
	if f.fail("panic") {
		panic("the code of the store is broken")
	}
	if f.fail("create") {
		return db.Campaign{}, false, errStore
	}
	return f.Store.CreateCampaignOnce(ctx, brief, key)
}

func (f *failingStore) ClaimAttempt(ctx context.Context, id int64) (db.Campaign, error) {
	if f.fail("claim attempt") {
		return db.Campaign{}, errStore
	}
	return f.Store.ClaimAttempt(ctx, id)
}

func (f *failingStore) AnswerQuestions(ctx context.Context, id int64, round int, a []db.Answer) (db.Campaign, bool, error) {
	if f.fail("answer") {
		return db.Campaign{}, false, errStore
	}
	return f.Store.AnswerQuestions(ctx, id, round, a)
}

func (f *failingStore) ClaimContent(ctx context.Context, id int64, version int) (db.Campaign, error) {
	if f.fail("claim content") {
		return db.Campaign{}, errStore
	}
	return f.Store.ClaimContent(ctx, id, version)
}

func (f *failingStore) FinishAttempt(ctx context.Context, id int64, attempt int, o db.Outcome) error {
	if f.fail("finish attempt") {
		return errStore
	}
	return f.Store.FinishAttempt(ctx, id, attempt, o)
}

func (f *failingStore) FinishContent(ctx context.Context, id int64, attempt int, t content.Texts, problem string) error {
	if f.fail("finish content") {
		return errStore
	}
	return f.Store.FinishContent(ctx, id, attempt, t, problem)
}

func wrapping(wrap func(*db.Store) *failingStore) func(*db.Store) httpapi.CampaignStore {
	return func(s *db.Store) httpapi.CampaignStore { return wrap(s) }
}

// Row 15: however the work ends, its place is free again, and only its own.
func TestThePlaceIsFreeAgainWhateverTheEnd(t *testing.T) {
	t.Parallel()
	broken := ends{err: errors.New("no")}
	unsupported := ends{tool: composer.ReportUnsupported, input: `{"phrase":"filling"}`}
	for name, c := range map[string]struct {
		segment ends
		text    *ends // of the first text, if the segment leads to one
		store   string
	}{
		"an error of the segment":    {segment: broken},
		"a panic in the segment":     {segment: ends{panics: true}},
		"a question":                 {segment: asQuestion},
		"unsupported":                {segment: unsupported},
		"a finished text":            {segment: asRule, text: &asText},
		"an error of the text":       {segment: asRule, text: &broken},
		"a panic in the text":        {segment: asRule, text: &ends{panics: true}},
		"the segment is not stored":  {segment: asRule, store: "finish attempt"},
		"the text cannot be started": {segment: asRule, store: "claim content"},
		"the text is not stored":     {segment: asRule, text: &asText, store: "finish content"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var fails atomic.Value
			fails.Store("")
			_, s, g := prepared(t, func(store *db.Store) *failingStore { return &failingStore{store, &fails} })
			fails.Store(c.store)
			// Two turns: a place given back twice would let a sixth in.
			for turn := range 2 {
				s.fill(t, g, places)
				s.full(t, fmt.Sprintf("turn %d", turn+1))
				if t.Failed() {
					return
				}
				g.release(t, places, c.segment)
				if c.text != nil {
					g.holds(t, places)
					g.release(t, places, *c.text)
				}
				g.holds(t, 0)
			}
			s.fill(t, g, places)
			s.full(t, "at last")
		})
	}
}

// Row 15: a request whose work is not stored uses no place up.
func TestAStoreThatRefusesTheStartUsesNoPlace(t *testing.T) {
	t.Parallel()
	for door, method := range []string{"create", "claim attempt", "answer", "claim content"} {
		t.Run(doors[door].name, func(t *testing.T) {
			t.Parallel()
			var fails atomic.Value
			fails.Store("")
			setup, s, g := prepared(t, func(store *db.Store) *failingStore { return &failingStore{store, &fails} })
			w := doors[door].make(t, setup, 0)
			fails.Store(method)
			for range 20 {
				if rec := s.do(w); rec.Code != 500 {
					t.Fatalf("with a failing store: %d %s, want 500", rec.Code, rec.Body)
				}
			}
			fails.Store("")
			s.fill(t, g, places)
			s.full(t, "after 20 failures")
		})
	}
}

// Row 15: a request refused for its own reasons uses no place up.
func TestARequestRefusedForItsOwnReasonsUsesNoPlace(t *testing.T) {
	t.Parallel()
	setup, s, g := prepared(t, nil)
	retry, answers, text := doors[1].make(t, setup, 0), doors[2].make(t, setup, 0), doors[3].make(t, setup, 0)
	answered := doors[2].make(t, setup, 1)
	if rec := setup.do(answered); rec.Code != 202 {
		t.Fatalf("answers: %d %s", rec.Code, rec.Body)
	}
	setup.reaches(t, answered.id, "ready")
	setup.content(t, answered.id, "ready")

	const key = "44444444-4444-4444-4444-444444444444"
	header := map[string]string{"Idempotency-Key": key}
	if rec := setup.request("POST", "/api/campaigns", newBrief("with a key").body, header); rec.Code != 201 {
		t.Fatalf("a brief with a key: %d %s", rec.Code, rec.Body)
	}

	for i, c := range []struct {
		path, body, key string
		want            int
	}{
		{"/api/campaigns", `{"brief":""}`, "", 400},
		{"/api/campaigns", `{`, "", 400},
		{"/api/campaigns", newBrief("a").body, "no-uuid", 400},
		{"/api/campaigns", newBrief("another").body, key, 409},
		{"/api/campaigns", newBrief("with a key").body, key, 200},
		{"/api/campaigns/999999/segment", "", "", 404},
		{"/api/campaigns/abc/segment", "", "", 404},
		{fmt.Sprintf("/api/campaigns/%d/segment", text.id), "", "", 409},
		{answersPath(999999), oneAnswer, "", 404},
		{answers.path, `{`, "", 400},
		{answers.path, `{"round":1,"answers":[{"option":9}]}`, "", 400},
		{answers.path, `{"round":2,"answers":[{"option":1}]}`, "", 409},
		{answered.path, oneAnswer, "", 200},
		{answered.path, `{"round":1,"answers":[{"option":2}]}`, "", 409},
		{"/api/campaigns/999999/content", `{"version":1}`, "", 404},
		{text.path, `{}`, "", 400},
		{text.path, `{"version":999}`, "", 409},
		{fmt.Sprintf("/api/campaigns/%d/content", retry.id), `{"version":1}`, "", 409},
	} {
		headers := map[string]string{}
		if c.key != "" {
			headers["Idempotency-Key"] = c.key
		}
		for range 20 {
			if rec := s.request("POST", c.path, c.body, headers); rec.Code != c.want {
				t.Fatalf("case %d, POST %s %s: %d %s, want %d", i, c.path, c.body, rec.Code, rec.Body, c.want)
			}
		}
	}
	s.fill(t, g, places)
	s.full(t, "after the refused requests")
}

func TestReadingWorksWhileAllPlacesAreTaken(t *testing.T) {
	t.Parallel()
	setup, s, g := prepared(t, nil)
	id := setup.post(t, "ready")
	setup.content(t, id, "ready")
	s.fill(t, g, places)
	for _, path := range []string{"", "/%d", "/%d/recipients", "/%d/approval", "/%d/content"} {
		if path != "" {
			path = fmt.Sprintf(path, id)
		}
		s.send(t, "GET", "/api/campaigns"+path, "", 200, nil)
	}
	s.send(t, "GET", "/api/llm", "", 200, nil)
}

// Row 15: net/http catches the panic of a request; its place must not be lost.
func TestARequestThatPanicsUsesNoPlace(t *testing.T) {
	t.Parallel()
	var fails atomic.Value
	fails.Store("")
	_, s, g := prepared(t, func(store *db.Store) *failingStore { return &failingStore{store, &fails} })
	fails.Store("panic")
	for range 20 {
		func() {
			defer func() { _ = recover() }()
			s.do(newBrief("panics"))
		}()
	}
	fails.Store("")
	s.fill(t, g, places)
	s.full(t, "after 20 panics")
}
