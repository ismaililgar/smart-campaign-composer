package httpapi_test

import (
	"context"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/composer"
)

const bodyOfA = `{"round":1,"answers":[{"option":1}]}`

// Rows 5 and 6: many requests at the same time.
func TestAnswersAtTheSameTimeStartOneAttempt(t *testing.T) {
	for name, body := range map[string]func(i int) string{
		"the same":  func(int) string { return bodyOfA },
		"different": func(i int) string { return fmt.Sprintf(`{"round":1,"answers":[{"text":"answer %d"}]}`, i) },
	} {
		t.Run(name, func(t *testing.T) {
			m := oneRound()
			s := modelSite(t, m)
			id := open(t, s)
			var codes [20]int
			var wg sync.WaitGroup
			start := make(chan struct{})
			for i := range codes {
				wg.Go(func() {
					<-start
					codes[i] = s.request("POST", answersPath(id), body(i), nil).Code
				})
			}
			close(start)
			wg.Wait()
			count, winner := map[int]int{}, -1
			for i, code := range codes {
				count[code]++
				if code == 202 {
					winner = i
				}
			}
			other := 409
			if name == "the same" {
				other = 200
			}
			if count[202] != 1 || count[other] != 19 {
				t.Fatalf("statuses %v, want one 202 and 19 of %d", count, other)
			}
			v := s.reaches(t, id, "ready")
			want := given{audience, "A", false}
			if name == "different" {
				want = given{audience, fmt.Sprintf("answer %d", winner), true}
			}
			if !reflect.DeepEqual(v.Answered, []given{want}) {
				t.Errorf("shown %+v, want %+v", v.Answered, want)
			}
			s.jobs.Stop()
			if n := m.asked(); n != 2 {
				t.Errorf("%d segment calls, want 2", n)
			}
		})
	}
}

// Row 5: as after a lost answer of the server.
func TestTheSameAnswersAgainStartNothing(t *testing.T) {
	m := oneRound()
	s := modelSite(t, m)
	id := open(t, s)
	s.answerWith(t, id, bodyOfA, 202)
	s.reaches(t, id, "ready")
	s.content(t, id, "ready", "failed")
	before := s.snapshot(t, id)
	s.answerWith(t, id, bodyOfA, 200)
	s.refuseAnswers(t, "others when ready", id, `{"round":1,"answers":[{"option":2}]}`, 409)
	s.jobs.Stop()
	if after := s.snapshot(t, id); after != before || m.asked() != 2 {
		t.Errorf("%d segment calls; changed %s, was %s", m.asked(), after, before)
	}
}

// Row 9: the row is locked for a second.
func TestAnAnswerWaitsForASlowDatabase(t *testing.T) {
	s := modelSite(t, oneRound())
	id := open(t, s)
	ctx := context.Background()
	lock, err := s.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(ctx)
	if _, err := lock.Exec(ctx, "SELECT 1 FROM campaigns FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	code := make(chan int, 1)
	go func() { code <- s.request("POST", answersPath(id), bodyOfA, nil).Code }()
	select {
	case c := <-code:
		t.Errorf("answered %d while the row was locked", c)
		code <- c
	case <-time.After(time.Second):
	}
	if err := lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if c := <-code; c != 202 {
		t.Fatalf("%d, want 202", c)
	}
	s.reaches(t, id, "ready")
}

// Row 7: a campaign that is ready or approved and was never asked anything, and
// one that was.
func TestAReadyOrApprovedCampaignTakesNoAnswers(t *testing.T) {
	m := &model{segment: func(_ context.Context, f firstMessage) (string, string, error) {
		if f.Brief == vagueBrief && len(f.Clarifications) == 0 {
			return composer.AskClarification, noAudience, nil
		}
		return composer.ProposeSegment, everyoneRule, nil
	}}
	s := modelSite(t, m)
	s.exec(t, `INSERT INTO people VALUES
		(1, 'Ada', 'Er', 'Van', 'a@x.example', '+900000000001', true, true, '2025-01-01')`)
	plain := s.post(t, "a brief")
	s.content(t, plain, "ready")
	s.refuseAnswers(t, "ready, never asked", plain, bodyOfA, 409)

	answered := s.post(t, vagueBrief)
	s.reaches(t, answered, "question")
	s.answerWith(t, answered, bodyOfA, 202)
	s.reaches(t, answered, "ready")
	version := s.content(t, answered, "ready").Version
	p := s.approval(t, answered)
	s.send(t, "POST", fmt.Sprintf("/api/campaigns/%d/approval", answered),
		fmt.Sprintf(`{"version":%d,"list":%q,"repeats":[]}`, version, p.List), 200, nil)
	before := s.snapshot(t, answered)
	asked := m.asked()
	s.refuseAnswers(t, "never asked, another approved", plain, bodyOfA, 409)
	s.refuseAnswers(t, "approved, other answers", answered, `{"round":1,"answers":[{"option":2}]}`, 409)
	s.refuseAnswers(t, "approved, a next round", answered, `{"round":2,"answers":[{"option":1}]}`, 409)
	s.answerWith(t, answered, bodyOfA, 200)
	s.jobs.Stop()
	if after := s.snapshot(t, answered); after != before || m.asked() != asked {
		t.Errorf("changed %s, was %s; %d segment calls, were %d", after, before, m.asked(), asked)
	}
	if v := s.view(t, answered); !reflect.DeepEqual(v.Answered, []given{{audience, "A", false}}) {
		t.Errorf("approved: shown %+v", v.Answered)
	}
}
