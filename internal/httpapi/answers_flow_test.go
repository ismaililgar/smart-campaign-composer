package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"campaign-composer/internal/composer"
)

func wantSent(t *testing.T, what string, got, want []sent) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: the LLM got %+v, want %+v", what, got, want)
	}
}

// keys are the keys of the first message of a request.
func keys(t *testing.T, raw string) (names []string) {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("%q: %v", raw, err)
	}
	for k := range m {
		names = append(names, k)
	}
	slices.Sort(names)
	return names
}

// Rows 1, 10, 13 and 14: two rounds, then the rule and the texts by themselves,
// each made with exactly the answers so far.
func TestTheAnswersGoToTheNextAttemptsAndToTheContent(t *testing.T) {
	m := twoRounds()
	s := modelSite(t, m)
	id := s.post(t, vagueBrief)
	v := s.reaches(t, id, "question")
	if v.StateText != "Soru var" || v.Message != "" || v.CanRetry || v.Conditions != nil || v.Answered != nil ||
		v.Settings != nil {
		t.Errorf("with round 1 open: %+v", v)
	}
	if v.Questions == nil || v.Questions.Round != 1 ||
		!slices.Equal(v.Questions.texts(), []string{meaningText, amountText}) ||
		!slices.Equal(v.Questions.Items[0].Options,
			[]string{"Son 30 günde sipariş vermeyenler", "Sepetten sonra sipariş vermeyenler"}) ||
		!slices.Equal(v.Questions.Items[1].Options, []string{"En az 3 sipariş", "En az 5 sipariş"}) {
		t.Fatalf("questions %+v", v.Questions)
	}
	retry := fmt.Sprintf("/api/campaigns/%d/segment", id)
	refusal(t, "try again with an open question", s.request("POST", retry, "", nil), 409)

	s.answerWith(t, id, firstAnswers, 202)
	v = s.reaches(t, id, "question")
	if v.Questions == nil || v.Questions.Round != 2 || !slices.Equal(v.Questions.texts(), []string{periodText}) ||
		!reflect.DeepEqual(v.Answered, shownBoth[:2]) || v.CanRetry {
		t.Errorf("with round 2 open: %+v, questions %+v", v, v.Questions)
	}
	refusal(t, "try again with an open second question", s.request("POST", retry, "", nil), 409)

	// Round 1 again while round 2 is open.
	before := s.snapshot(t, id)
	s.answerWith(t, id, firstAnswers, 200)
	s.refuseAnswers(t, "other answers of round 1", id,
		`{"round":1,"answers":[{"option":1},{"text":"yalnız yeni müşteriler"}]}`, 409)
	if after := s.snapshot(t, id); after != before {
		t.Errorf("round 1 again changed: %s, was %s", after, before)
	}

	s.answerWith(t, id, secondAnswers, 202)
	v = s.reaches(t, id, "ready")
	first := s.content(t, id, "ready", "failed")
	if v.Questions != nil || !reflect.DeepEqual(v.Answered, shownBoth) || v.Message != "" {
		t.Errorf("ready: %+v", v)
	}
	s.produceAgain(t, id, first.Version)
	s.content(t, id, "ready", "failed")
	s.jobs.Stop()

	segments, writes := m.seen()
	if len(segments) != 3 || len(writes) != 2 {
		t.Fatalf("%d segment calls and %d content calls, want 3 and 2", len(segments), len(writes))
	}
	for i, want := range [][]sent{nil, sentFirst, sentBoth} {
		r := segments[i]
		got := messageOf(r)
		wantSent(t, fmt.Sprintf("segment call %d", i+1), got.Clarifications, want)
		wantKeys := []string{"brief", "clarifications", "source", "today"}
		if want == nil {
			wantKeys = []string{"brief", "source", "today"}
		}
		if names := keys(t, r.Messages[0].Text); got.Brief != vagueBrief || !slices.Equal(names, wantKeys) {
			t.Errorf("segment call %d: %s", i+1, r.Messages[0].Text)
		}
		if r.System != segments[0].System || !reflect.DeepEqual(r.Tools, segments[0].Tools) {
			t.Errorf("segment call %d: other instructions or tools", i+1)
		}
	}
	for i, r := range writes {
		wantSent(t, fmt.Sprintf("content call %d", i+1), messageOf(r).Clarifications, sentBoth)
		want := []string{"brief", "channels", "clarifications", "source"}
		if names := keys(t, r.Messages[0].Text); messageOf(r).Brief != vagueBrief || !slices.Equal(names, want) {
			t.Errorf("content call %d: %s", i+1, r.Messages[0].Text)
		}
	}
}

// Row 14: a brief without a question has no clarifications.
func TestWithoutAnswersNoClarificationsAreSent(t *testing.T) {
	m := &model{segment: func(context.Context, firstMessage) (string, string, error) {
		return composer.ProposeSegment, everyoneRule, nil
	}}
	s := modelSite(t, m)
	id := s.post(t, simpleBrief)
	s.content(t, id, "ready", "failed")
	s.jobs.Stop()
	segments, writes := m.seen()
	for _, r := range append(segments, writes...) {
		if strings.Contains(r.Messages[0].Text, "clarifications") {
			t.Errorf("sent %s", r.Messages[0].Text)
		}
	}
	if v := s.view(t, id); v.Answered != nil || v.Questions != nil {
		t.Errorf("shown %+v", v)
	}
}

// Row 13: two campaigns with the same brief keep their own answers.
func TestEveryCampaignSendsItsOwnAnswers(t *testing.T) {
	m := oneRound()
	s := modelSite(t, m)
	ids := map[string]int64{"Herkese": s.post(t, "a brief"), "İzmir'e": s.post(t, "a brief")}
	for _, id := range ids {
		s.reaches(t, id, "question")
	}
	for text, id := range ids {
		s.answerWith(t, id, fmt.Sprintf(`{"round":1,"answers":[{"text":%q}]}`, text), 202)
		s.reaches(t, id, "ready")
		s.content(t, id, "ready", "failed")
		segments, writes := m.seen()
		want := []sent{{audience, text, typedByMarketer}}
		wantSent(t, "segment", messageOf(segments[len(segments)-1]).Clarifications, want)
		wantSent(t, "content", messageOf(writes[len(writes)-1]).Clarifications, want)
		if v := s.view(t, id); !reflect.DeepEqual(v.Answered, []given{{audience, text, true}}) {
			t.Errorf("%s: shown %+v", text, v.Answered)
		}
	}
}

// Row 9: the process stops right after the answer; a retry uses the answers and
// counts no round.
func TestAProcessThatStopsAfterTheAnswerKeepsIt(t *testing.T) {
	entered := make(chan struct{}, 10)
	m := &model{}
	m.segment = func(ctx context.Context, f firstMessage) (string, string, error) {
		if len(f.Clarifications) == 0 {
			return composer.AskClarification, firstQuestions, nil
		}
		entered <- struct{}{}
		<-ctx.Done()
		return "", "", ctx.Err()
	}
	s := modelSite(t, m)
	id := s.post(t, vagueBrief)
	s.reaches(t, id, "question")
	s.answerWith(t, id, firstAnswers, 202)
	<-entered
	s.jobs.Stop()
	v := s.view(t, id)
	if v.State != "interrupted" || !v.CanRetry || v.Questions != nil || !reflect.DeepEqual(v.Answered, shownBoth[:2]) {
		t.Errorf("after the stop: %+v", v)
	}

	again := twoRounds()
	next := s.restarted(t, again, nil)
	next.send(t, "POST", fmt.Sprintf("/api/campaigns/%d/segment", id), "", 202, nil)
	v = next.reaches(t, id, "question")
	if v.Questions == nil || v.Questions.Round != 2 {
		t.Errorf("after the retry: %+v, questions %+v", v, v.Questions)
	}
	segments, _ := again.seen()
	wantSent(t, "the retry", messageOf(segments[0]).Clarifications, sentFirst)
}

// Row 9: a failed attempt keeps the answers, and an answer to a stopping process
// is kept too.
func TestAFailedAttemptAfterTheAnswerKeepsIt(t *testing.T) {
	var failing atomic.Bool
	failing.Store(true)
	m := &model{}
	m.segment = func(_ context.Context, f firstMessage) (string, string, error) {
		if len(f.Clarifications) == 0 {
			return composer.AskClarification, noAudience, nil
		}
		if failing.Load() {
			return "", "", errors.New("no answer")
		}
		return composer.ProposeSegment, everyoneRule, nil
	}
	s := modelSite(t, m)
	id := open(t, s)
	s.answerWith(t, id, `{"round":1,"answers":[{"option":2}]}`, 202)
	v := s.reaches(t, id, "failed")
	want := []given{{audience, "B", false}}
	if !v.CanRetry || !reflect.DeepEqual(v.Answered, want) {
		t.Errorf("failed: %+v", v)
	}
	failing.Store(false)
	s.send(t, "POST", fmt.Sprintf("/api/campaigns/%d/segment", id), "", 202, nil)
	s.reaches(t, id, "ready")
	segments, _ := m.seen()
	wantSent(t, "the retry", messageOf(segments[len(segments)-1]).Clarifications,
		[]sent{{audience, "B", chosenByMarketer}})

	stopping := open(t, s)
	s.jobs.Stop()
	s.answerWith(t, stopping, `{"round":1,"answers":[{"option":1}]}`, 202)
	if v := s.view(t, stopping); v.State != "interrupted" || !reflect.DeepEqual(v.Answered, []given{{audience, "A", false}}) {
		t.Errorf("answered while stopping: %+v", v)
	}
}

// Row 10: after two answered rounds a third question asks for another brief.
func TestAThirdQuestionAsksForAnotherBrief(t *testing.T) {
	m := &model{segment: func(_ context.Context, f firstMessage) (string, string, error) {
		if len(f.Clarifications) == 2 {
			return composer.AskClarification, secondQuestions, nil
		}
		return composer.AskClarification, firstQuestions, nil
	}}
	s := modelSite(t, m)
	id := s.post(t, vagueBrief)
	s.reaches(t, id, "question")
	s.answerWith(t, id, firstAnswers, 202)
	s.reaches(t, id, "question")
	s.answerWith(t, id, secondAnswers, 202)
	v := s.reaches(t, id, "rewrite")
	const message = "İki tur sorudan sonra da brief netleşmedi. Brief'i yeniden yazın."
	if v.StateText != "Brief yeniden yazılmalı" || v.Message != message || v.CanRetry || v.Questions != nil ||
		!reflect.DeepEqual(v.Answered, shownBoth) || v.Conditions != nil || v.Settings != nil {
		t.Errorf("rewrite: %+v", v)
	}
	var list struct{ Campaigns []campaign }
	s.send(t, "GET", "/api/campaigns", "", 200, &list)
	if len(list.Campaigns) != 1 || list.Campaigns[0].State != "rewrite" || list.Campaigns[0].CanRetry ||
		list.Campaigns[0].StateText != "Brief yeniden yazılmalı" {
		t.Errorf("list %+v", list)
	}
	before := s.snapshot(t, id)
	refusal(t, "try again", s.request("POST", fmt.Sprintf("/api/campaigns/%d/segment", id), "", nil), 409)
	refusal(t, "content", s.again(id, 1), 409)
	s.send(t, "GET", fmt.Sprintf("/api/campaigns/%d/recipients", id), "", 409, nil)
	s.refuseAnswers(t, "a third round", id, `{"round":3,"answers":[{"option":1}]}`, 409)
	s.refuseAnswers(t, "other answers of round 2", id, `{"round":2,"answers":[{"option":2}]}`, 409)
	s.answerWith(t, id, secondAnswers, 200)
	s.jobs.Stop()
	if after := s.snapshot(t, id); after != before {
		t.Errorf("changed: %s, was %s", after, before)
	}
	segments, writes := m.seen()
	if len(segments) != 3 || len(writes) != 0 {
		t.Errorf("%d segment calls and %d content calls, want 3 and 0", len(segments), len(writes))
	}
}
