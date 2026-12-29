package httpapi_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"campaign-composer/internal/composer"
)

// Rows 13 and 14, outcome 5: from the blind check. Two campaigns of one brief,
// answered differently at the same moment and approved, each reach only their
// own people.
func TestCampaignsOfOneBriefReachThePeopleOfTheirOwnAnswers(t *testing.T) {
	cityRule := func(city string) string {
		return `{"everyone":false,"items":[{"id":"g","parent":null,"connective":"and"},` +
			`{"id":"c","parent":"g","field":"city","operator":"in","cities":["` + city + `"]}]}`
	}
	s := modelSite(t, &model{segment: func(_ context.Context, m firstMessage) (string, string, error) {
		if len(m.Clarifications) == 0 {
			return composer.AskClarification, noAudience, nil
		}
		return composer.ProposeSegment, cityRule(strings.Fields(m.Clarifications[0].Answer)[0]), nil
	}})
	s.exec(t, `INSERT INTO people VALUES
		(1, 'Ada', 'Er', 'İzmir', 'a@x.example', '+900000000001', true, true, '2025-01-01'),
		(2, 'Can', 'Er', 'Van', 'b@x.example', '+900000000002', true, false, '2025-01-01'),
		(3, 'Ece', 'Er', 'Van', 'c@x.example', '+900000000003', false, false, '2025-01-01')`)
	want := map[int64]string{open(t, s): "İzmir 1 email,İzmir 1 sms", open(t, s): "Van 2 sms"}
	body := func(city string) string {
		return `{"round":1,"answers":[{"text":"` + city + ` olsun"}]}`
	}
	var wg sync.WaitGroup
	for id, messages := range want {
		wg.Go(func() { s.request("POST", answersPath(id), body(strings.Fields(messages)[0]), nil) })
	}
	wg.Wait()
	for id, messages := range want {
		city := strings.Fields(messages)[0]
		s.approve(t, id, s.content(t, id, "ready").Version)
		var got string
		err := s.owner.QueryRow(context.Background(), `SELECT string_agg(p.city || ' ' || p.id || ' ' || m.channel, ','
			ORDER BY m.channel) FROM messages m JOIN people p ON p.id = m.person_id WHERE m.campaign_id = $1`, id).Scan(&got)
		if err != nil || got != messages {
			t.Errorf("%s: messages %q, %v; want %q", city, got, err, messages)
		}
		before := s.snapshot(t, id)
		s.answerWith(t, id, body(city), 200)
		s.refuseAnswers(t, "other answers after the approval", id, bodyOfA, 409)
		if s.snapshot(t, id) != before {
			t.Errorf("an answer changed the approved campaign %d", id)
		}
	}
}
