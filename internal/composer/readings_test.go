package composer_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/composer"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/segment"
)

// The brief of the case has two readings: no order in the same 30 days, or none
// after the last cart addition. Claude has asked once and chosen once.
const caseBrief = "Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun."

func within(f segment.Field, op segment.Operator, n int) segment.Condition {
	return segment.Condition{Field: f, Operator: op, Value: segment.Number(n)}
}

func between(f segment.Field, op segment.Operator, from, to calendar.Date) segment.Condition {
	return segment.Condition{Field: f, Operator: op, Value: segment.DateRange{From: &from, To: &to}}
}

func november(day int) calendar.Date { return calendar.Date{Year: 2026, Month: 11, Day: day} }

// Rows 22 to 24.
func TestDifferencesOfAReadingThatWasNotAsked(t *testing.T) {
	thirty, first, last := 30, november(1), november(15)
	cart, none := within(segment.CartAdded, segment.InLastDays, 30), days(30)
	carts := segment.Condition{Field: segment.CartCount, Operator: segment.AtLeast, Value: segment.Number(2), LastDays: &thirty}
	zero := func(op segment.Operator, n int) segment.Condition {
		return segment.Condition{Field: segment.OrderCount, Operator: op, Value: segment.Number(n), LastDays: &thirty}
	}
	after := segment.Condition{Field: segment.PurchasedAfterLastCart, Operator: segment.No}
	inDates := []segment.Node{between(segment.CartAdded, segment.InDates, first, last), between(segment.Purchased, segment.NotInDates, first, last)}
	shared, late := composer.PeriodShared, composer.AfterLastCart

	for name, c := range map[string]struct {
		brief   string
		nodes   []segment.Node
		answers []composer.Answer
		want    composer.DifferenceCode // empty: none
	}{
		"the brief of the case":        {caseBrief, []segment.Node{in("İstanbul"), cart, none}, nil, shared},
		"in words":                     {"son otuz günde sepete atıp almayanlara", []segment.Node{cart, none}, nil, shared},
		"as a month":                   {"Son bir ayda sepetini doldurup almadan çıkanlara", []segment.Node{cart, none}, nil, shared},
		"deep in the rule":             {"son 30 günde sepete atıp almayanlara", []segment.Node{segment.Group{Connective: segment.Or, Children: []segment.Node{segment.Group{Connective: segment.And, Children: []segment.Node{cart, none}}, after}}}, []composer.Answer{{Text: "sonra", Typed: true}}, shared},
		"two cart additions":           {"son 30 günde sepete iki kez ekleyip almayanlara", []segment.Node{carts, none}, nil, shared},
		"no order as a number":         {"son 30 günde sepete atıp almayanlara", []segment.Node{cart, zero(segment.Equal, 0)}, nil, shared},
		"at most no order":             {"son 30 günde sepete atıp almayanlara", []segment.Node{cart, zero(segment.AtMost, 0)}, nil, shared},
		"less than one order":          {"son 30 günde sepete atıp almayanlara", []segment.Node{cart, zero(segment.Less, 1)}, nil, shared},
		"dates":                        {"1-15 Kasım arasında sepetine ürün ekleyip almayanlara %15 indirim", inDates, nil, shared},
		"a whole month":                {"Kasım ayında sepetine ekleyip almayanlara", inDates, nil, shared},
		"an answer that leaves it":     {caseBrief, []segment.Node{in("İstanbul"), cart, none}, []composer.Answer{{Text: "hepsi", Typed: true}}, shared},
		"the other reading":            {caseBrief, []segment.Node{in("İstanbul"), cart, after}, nil, late},
		"named twice":                  {"Son 30 günde sepetine ürün ekleyen ve son 30 günde alışveriş yapmayanlara", []segment.Node{cart, none}, nil, ""},
		"named again in other words":   {"son 30 günde sepete ekleyen ama bir aydır almayanlara", []segment.Node{cart, none}, nil, ""},
		"dates named twice":            {"1-15 Kasım arasında sepete ekleyen, 1-15 Kasım arasında almayanlara", inDates, nil, ""},
		"a month named twice":          {"Kasım'da sepete ekleyen ama Kasım'da almayanlara", inDates, nil, ""},
		"an option says it":            {caseBrief, []segment.Node{in("İstanbul"), cart, none}, []composer.Answer{{Text: "Son 30 günde hiç sipariş vermemiş olanlar"}}, ""},
		"a typed answer says it":       {caseBrief, []segment.Node{in("İstanbul"), cart, none}, []composer.Answer{{Text: "30 gündür almayanlar", Typed: true}}, ""},
		"other days":                   {"Son 30 günde sepete ekleyip 7 gündür almayanlara", []segment.Node{cart, days(7)}, nil, ""},
		"not in the cart":              {"son 30 günde ne sepete ekleyen ne alan", []segment.Node{within(segment.CartAdded, segment.NotInLastDays, 30), none}, nil, ""},
		"both did":                     {"son 30 günde sepete ekleyip alanlara", []segment.Node{cart, within(segment.Purchased, segment.InLastDays, 30)}, nil, ""},
		"some orders":                  {"son 30 günde sepete ekleyip bir kez alanlara", []segment.Node{cart, zero(segment.Equal, 1)}, nil, ""},
		"after the last, said":         {"Son 30 günde sepete ekleyip sonra almayanlara", []segment.Node{cart, after}, nil, ""},
		"since that day":               {"son 30 günde sepetine bir şey ekleyip o günden beri almayanlara", []segment.Node{cart, after}, nil, ""},
		"after the last, by an option": {caseBrief, []segment.Node{in("İstanbul"), cart, after}, []composer.Answer{{Text: "Sepete son ekleme yaptıktan sonra sipariş vermemiş olanlar"}}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			var want []composer.Difference
			if c.want != "" {
				want = []composer.Difference{{Code: c.want}}
			}
			if got := composer.Differences(c.brief, all(t, c.nodes...), c.answers...); !slices.Equal(got, want) {
				t.Errorf("%q: %v, want %v", c.brief, got, want)
			}
		})
	}
}

const (
	cartItem  = `{"id":"c","parent":"g","field":"cart_added","operator":"in_last_days","last_days":30}`
	sameDays  = `{"id":"p","parent":"g","field":"purchased","operator":"not_in_last_days","last_days":30}`
	afterCart = `{"id":"p","parent":"g","field":"purchased_after_last_cart","operator":"no"}`
)

func ruleOf(items ...string) llm.Response {
	return respond(call("r", composer.ProposeSegment, `{"everyone":false,"items":[{"id":"g","parent":null,"connective":"and"},`+strings.Join(items, ",")+`]}`))
}

// failsAfter is a script whose answers end with an error.
type failsAfter struct {
	script
	after int
}

func (f *failsAfter) Respond(ctx context.Context, r llm.Request) (llm.Response, error) {
	if len(f.requests) == f.after {
		f.requests = append(f.requests, r)
		return llm.Response{}, &llm.CallError{Kind: llm.Busy}
	}
	return f.script.Respond(ctx, r)
}

// Rows 22 and 25.
func TestARuleWithAReadingThatWasNotAskedGoesBackOnce(t *testing.T) {
	copied, late := ruleOf(cartItem, sameDays), ruleOf(cartItem, afterCart)
	asks := respond(call("q", composer.AskClarification, `{"questions":[{"kind":"meaning","phrase":"alışveriş yapmayan","options":["Birinci","İkinci"]}]}`))
	stops := respond(call("u", composer.ReportUnsupported, `{"phrase":"alışveriş yapmayan"}`))
	mute := respond()
	for name, c := range map[string]struct {
		responses []llm.Response
		requests  int
		kind      composer.Kind
		last      string // the last condition of the rule
	}{
		"it asks":                     {[]llm.Response{copied, asks}, 2, composer.Question, ""},
		"it asks, the wider reading":  {[]llm.Response{late, asks}, 2, composer.Question, ""},
		"it stays with the rule":      {[]llm.Response{copied, copied}, 2, composer.Rule, "same"},
		"it takes the other reading":  {[]llm.Response{copied, late}, 2, composer.Rule, "after"},
		"it stops":                    {[]llm.Response{copied, stops}, 2, composer.Unsupported, ""},
		"it says nothing usable":      {[]llm.Response{copied, mute}, 5, composer.Rule, "same"},
		"the rule comes at the end":   {[]llm.Response{mute, mute, mute, mute, copied}, 5, composer.Rule, "same"},
		"an invalid one, then a rule": {[]llm.Response{copied, invalid, late}, 3, composer.Rule, "after"},
	} {
		t.Run(name, func(t *testing.T) {
			client := &script{responses: c.responses}
			result, err := composer.Compose(context.Background(), client, caseBrief, today)
			if err != nil || result.Kind != c.kind || len(client.requests) != c.requests {
				t.Fatalf("%s, %v after %d requests; want %s after %d", result.Kind, err, len(client.requests), c.kind, c.requests)
			}
			if c.last != "" {
				want := segment.Node(days(30))
				if c.last == "after" {
					want = segment.Condition{Field: segment.PurchasedAfterLastCart, Operator: segment.No}
				}
				if root, ok := result.Rule.Root(); !ok || len(root.Children) != 2 || root.Children[1] != want {
					t.Errorf("rule %+v, want its last condition %+v", root, want)
				}
			}
		})
	}
}

func TestARuleThatGoesBackIsAnErrorThatNamesTheTool(t *testing.T) {
	client := &script{responses: []llm.Response{ruleOf(cartItem, sameDays)}}
	if _, err := composer.Compose(context.Background(), client, caseBrief, today); err != nil || len(client.requests) != 2 {
		t.Fatalf("%v after %d requests, want 2", err, len(client.requests))
	}
	sent := client.requests[1].Messages
	results := sent[len(sent)-1].Results
	if len(results) != 1 || results[0].CallID != "r" || !results[0].IsError || !strings.Contains(results[0].Content, composer.AskClarification) {
		t.Errorf("sent back %+v, want one error for the call that names %s", results, composer.AskClarification)
	}
}

func TestAnErrorAfterARuleWentBackIsTheResult(t *testing.T) {
	client := &failsAfter{script{responses: []llm.Response{ruleOf(cartItem, sameDays)}}, 1}
	result, err := composer.Compose(context.Background(), client, caseBrief, today)
	var failed *llm.CallError
	if !errors.As(err, &failed) || result.Kind != "" || len(client.requests) != 2 {
		t.Errorf("%+v, %v after %d requests; want the error after 2", result, err, len(client.requests))
	}
}

// Rows 24 and 25: nothing is open, or the marketer was asked already.
func TestARuleIsTakenAtOnce(t *testing.T) {
	for name, c := range map[string]struct {
		brief   string
		answers []composer.Answer
	}{
		"the period is named twice": {"Son 30 günde sepetine ürün ekleyen ve son 30 günde alışveriş yapmayanlara", nil},
		"the marketer has answered": {caseBrief, []composer.Answer{{Question: "“alışveriş yapmayan” ile hangisini kastediyorsunuz?", Text: "hepsi", Typed: true}}},
	} {
		t.Run(name, func(t *testing.T) {
			client := &script{responses: []llm.Response{ruleOf(cartItem, sameDays)}}
			result, err := composer.Compose(context.Background(), client, c.brief, today, c.answers...)
			if err != nil || result.Kind != composer.Rule || len(client.requests) != 1 {
				t.Errorf("%s, %v after %d requests; want a rule after 1", result.Kind, err, len(client.requests))
			}
		})
	}
}

// The rule that Claude gave for the brief of the case in the first run of the eval.
func TestTheRuleOfTheFirstRunForTheBriefOfTheCaseGoesBack(t *testing.T) {
	city := `{"id":"i","parent":"g","field":"city","operator":"in","cities":["İstanbul"]}`
	client := &script{responses: []llm.Response{ruleOf(city, cartItem, sameDays), respond(call("q", composer.AskClarification,
		`{"questions":[{"kind":"meaning","phrase":"alışveriş yapmayan","options":["Sepete son ekleme yaptıktan sonra sipariş vermemiş olanlar","Son 30 günde hiç sipariş vermemiş olanlar"]}]}`))}}
	result, err := composer.Compose(context.Background(), client, caseBrief, today)
	if err != nil || result.Kind != composer.Question || len(client.requests) != 2 {
		t.Errorf("%s, %v after %d requests; want a question after 2", result.Kind, err, len(client.requests))
	}
}
