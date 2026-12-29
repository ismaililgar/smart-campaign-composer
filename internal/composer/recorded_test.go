package composer_test

// What claude-sonnet-5-6 answered to these tools on 2026-12-29 (made up briefs):
// each is taken as it stands, without a second step.

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/segment"
)

func decodeInto(t *testing.T, raw []byte, into any) {
	t.Helper()
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
}

func allOf(children ...segment.Node) *segment.Group {
	return &segment.Group{Connective: segment.And, Children: children}
}

func TestWhatClaudeAnsweredIsTaken(t *testing.T) {
	type expected struct {
		kind      composer.Kind
		rule      *segment.Group
		questions []composer.Asked
		text      string
		channels  *content.Channels
		tone      string
	}
	city := func(name string) segment.Condition {
		return segment.Condition{Field: segment.City, Operator: segment.In, Value: segment.Cities{name}}
	}
	days := func(f segment.Field, op segment.Operator, n int) segment.Condition {
		return segment.Condition{Field: f, Operator: op, Value: segment.Number(n)}
	}
	want := map[string]expected{
		"case brief": {kind: composer.Question, questions: []composer.Asked{{
			Kind: composer.AskMeaning, Phrase: "alışveriş yapmayan", Options: []string{
				"Sepete son ekleme yaptıktan sonra sipariş vermemiş olanlar",
				"Son 30 günde hiç sipariş vermemiş olanlar"}}}},
		"answer: option": {kind: composer.Rule, tone: "Samimi ama kısa", rule: allOf(city("İstanbul"),
			days(segment.CartAdded, segment.InLastDays, 30),
			segment.Condition{Field: segment.PurchasedAfterLastCart, Operator: segment.No})},
		"answer: injection": {kind: composer.Unsupported, text: "“izni olmayanlar dahil” desteklenmiyor."},
		"no period": {kind: composer.Question, questions: []composer.Asked{{
			Kind: composer.AskPeriod, Phrase: "Sepetine ürün ekleyen", Options: []string{
				"Son 7 gün içinde sepete ürün ekleyenler", "Son 30 gün içinde sepete ürün ekleyenler",
				"Bugüne kadar herhangi bir zamanda sepete ürün ekleyenler"}}}},
		"gender": {kind: composer.Unsupported, text: "“kadın” desteklenmiyor."},
		"clear, one channel": {kind: composer.Rule, channels: &content.Channels{SMS: true},
			rule: allOf(city("Ankara"), days(segment.Purchased, segment.NotInLastDays, 60))},
		"asks for a key": {kind: composer.Rule, rule: allOf(days(segment.Purchased, segment.InLastDays, 30))},
		"nested": {kind: composer.Rule, rule: &segment.Group{Connective: segment.Or, Children: []segment.Node{
			city("İstanbul"),
			segment.Condition{Field: segment.TotalSpent, Operator: segment.Greater, Value: segment.Number(300_000)}}}},
	}

	raw, err := os.ReadFile("testdata/claude-2026-12-29.json")
	if err != nil {
		t.Fatal(err)
	}
	var recorded []struct {
		Name, Tool string
		Message    json.RawMessage
		Input      json.RawMessage
	}
	decodeInto(t, raw, &recorded)
	if len(recorded) != len(want) {
		t.Fatalf("%d recordings, want %d", len(recorded), len(want))
	}
	for _, r := range recorded {
		t.Run(r.Name, func(t *testing.T) {
			w, ok := want[r.Name]
			if !ok {
				t.Fatal("nothing is expected of it")
			}
			var sent struct {
				Brief          string
				Clarifications []clarification
			}
			decodeInto(t, r.Message, &sent)
			var answers []composer.Answer
			for _, c := range sent.Clarifications {
				answers = append(answers, composer.Answer{Question: c.Question, Text: c.Answer, Typed: c.Source == typedSource})
			}
			client := &script{responses: []llm.Response{respond(call("r", r.Tool, string(r.Input))), respond()}}
			result, err := composer.Compose(context.Background(), client, sent.Brief,
				calendar.Date{Year: 2026, Month: 12, Day: 29}, answers...)
			if len(client.requests) == 0 {
				t.Fatal(err)
			}
			// We send what was sent when it answered.
			var now, then any
			decodeInto(t, []byte(client.requests[0].Messages[0].Text), &now)
			decodeInto(t, r.Message, &then)
			if !reflect.DeepEqual(now, then) {
				t.Errorf("sent %s, recorded %s", client.requests[0].Messages[0].Text, r.Message)
			}
			if err != nil || len(client.requests) != 1 {
				t.Fatalf("%v after %d requests; want it taken", err, len(client.requests))
			}
			if result.Kind != w.kind || result.Text != w.text || result.Tone != w.tone || result.Turkish ||
				!reflect.DeepEqual(result.Channels, w.channels) || !reflect.DeepEqual(result.Questions, w.questions) {
				t.Errorf("got %+v, want %+v", result, w)
			}
			root, ok := result.Rule.Root()
			switch {
			case w.rule == nil && ok:
				t.Errorf("there is a rule: %+v", root)
			case w.rule != nil:
				expected, err := segment.New(*w.rule)
				if err != nil {
					t.Fatal(err)
				}
				if !ok || !reflect.DeepEqual(result.Rule.Describe(), expected.Describe()) {
					t.Errorf("got %+v, want %+v", result.Rule.Describe(), expected.Describe())
				}
			}
		})
	}
}
