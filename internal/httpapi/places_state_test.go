package httpapi_test

// With no place free the marketer still reads what is true of a campaign.

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
)

// errorIn is the text for the screen of an answer, or nothing.
func errorIn(rec *httptest.ResponseRecorder) string {
	var body struct{ Error string }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return body.Error
}

func segmentWork(id int64) work {
	return work{"POST", fmt.Sprintf("/api/campaigns/%d/segment", id), "", 202, id}
}

func contentWork(id int64, version int) work {
	return work{"POST", fmt.Sprintf("/api/campaigns/%d/content", id), fmt.Sprintf(`{"version":%d}`, version), 202, id}
}

// Row 13: a request that would start nothing is answered the same with places
// free and with none.
func TestWithNoPlaceFreeARefusalStillSaysWhy(t *testing.T) {
	t.Parallel()
	const (
		noRetry  = "Bu kampanya şu anda yeniden denenemez."
		gone     = "Böyle bir kampanya yok."
		changed  = "Kampanya bu arada değişti. Güncel hâline bakıp yeniden deneyin."
		writing  = "Metin şu anda hazırlanıyor."
		notReady = "Kampanyanın segmenti henüz hazır değil."
		approved = "Kampanya onaylandı, artık değiştirilemez."
	)
	setup, s, g := prepared(t, nil)
	setup.exec(t, `INSERT INTO people VALUES
		(1, 'Ada', 'Er', 'Van', 'a@x.example', '+900000000001', true, true, '2025-01-01')`)
	ready := func(brief string) (int64, int) {
		id := setup.post(t, brief)
		return id, setup.content(t, id, "ready").Version
	}

	// Two pieces of work of s, each by a campaign that is asked about below.
	running := doors[1].make(t, setup, 0)
	writingID, before := ready("ready, written again")
	for _, w := range []work{running, contentWork(writingID, before)} {
		if rec := s.do(w); rec.Code != 202 {
			t.Fatalf("%s: %d %s", w.path, rec.Code, rec.Body)
		}
	}
	g.holds(t, 2)
	current := s.campaign(t, writingID).Version

	readyID, readyVersion := ready("ready")
	question := doors[2].make(t, setup, 1)
	rewrite := doors[2].make(t, setup, 2)
	setup.exec(t, "UPDATE campaigns SET state = 'rewrite' WHERE id = $1", rewrite.id)
	staleID, stale := ready("ready, then newer")
	setup.produceAgain(t, staleID, stale)
	setup.content(t, staleID, "ready")
	approvedID, approvedVersion := ready("ready, then approved")
	setup.approve(t, approvedID, approvedVersion)

	failed := doors[1].make(t, setup, 3)
	interrupted := doors[1].make(t, setup, 4)
	setup.exec(t, `UPDATE campaigns SET state = 'preparing', attempt_ends_at = now() - interval '1 second'
		WHERE id = $1`, interrupted.id)
	validID, validVersion := ready("ready, valid")
	expiredID, expiredVersion := ready("ready, left over")
	setup.exec(t, "UPDATE campaigns SET content_ends_at = now() - interval '1 second' WHERE id = $1", expiredID)
	if got := s.campaign(t, expiredID).Content.State; got != "interrupted" {
		t.Fatalf("content %s, want interrupted", got)
	}

	cases := []struct {
		name   string
		w      work
		status int
		text   string
	}{
		{"try again, its own attempt runs", segmentWork(running.id), 409, noRetry},
		{"try again, its own text is written", segmentWork(writingID), 409, noRetry},
		{"try again, ready", segmentWork(readyID), 409, noRetry},
		{"try again, a question", segmentWork(question.id), 409, noRetry},
		{"try again, rewrite", segmentWork(rewrite.id), 409, noRetry},
		{"try again, no campaign", segmentWork(999999), 404, gone},
		{"new text, an old version", contentWork(staleID, stale), 409, changed},
		{"new text, its own text is written", contentWork(writingID, current), 409, writing},
		{"new text, no segment", contentWork(failed.id, 1), 409, notReady},
		{"new text, approved", contentWork(approvedID, s.campaign(t, approvedID).Version), 409, approved},
		{"new text, no campaign", contentWork(999999, 1), 404, gone},
	}
	ask := func(when string) (answers []string) {
		t.Helper()
		for _, c := range cases {
			id := c.w.id
			if id == 999999 {
				id = 0
			}
			was := s.kept(t, id)
			rec := s.do(c.w)
			if rec.Code != c.status || errorIn(rec) != c.text {
				t.Errorf("%s, %s: %d %q, want %d %q", c.name, when, rec.Code, errorIn(rec), c.status, c.text)
			}
			if is := s.kept(t, id); is != was {
				t.Errorf("%s, %s: changed %s into %s", c.name, when, was, is)
			}
			answers = append(answers, fmt.Sprintf("%d %s", rec.Code, rec.Body))
		}
		return answers
	}
	free := ask("places free")
	for i := range places - 2 {
		if rec := s.do(newBrief(fmt.Sprintf("filling %d", i))); rec.Code != 201 {
			t.Fatalf("a brief that fills a place: %d %s", rec.Code, rec.Body)
		}
	}
	g.holds(t, places)
	for i, got := range ask("no place free") {
		if got != free[i] {
			t.Errorf("%s: %s with no place free, %s with places free", cases[i].name, got, free[i])
		}
	}
	g.holds(t, places)
	if p := g.peak.Load(); p != places {
		t.Errorf("%d calls of the LLM at once, want %d", p, places)
	}

	// What may start something is refused for want of a place, and only for that.
	controls := []work{failed, interrupted, contentWork(validID, validVersion), contentWork(expiredID, expiredVersion),
		contentWork(readyID, readyVersion)}
	for _, w := range controls {
		was := s.kept(t, w.id)
		refusal(t, w.path+" with no place free", s.do(w), 429)
		if is := s.kept(t, w.id); is != was {
			t.Errorf("%s: the refused request changed %s into %s", w.path, was, is)
		}
	}
	end := asQuestion
	end.text = asText.text
	g.release(t, places, end)
	g.holds(t, 0)
	for _, w := range controls {
		if rec := s.eventually(t, w); rec.Code != 202 {
			t.Errorf("%s once a place is free: %d %s, want 202", w.path, rec.Code, rec.Body)
		}
	}
}
