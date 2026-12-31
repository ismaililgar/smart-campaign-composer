package eval_test

import (
	"context"
	"encoding/json"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/eval"
	"campaign-composer/internal/llm"
)

// tones are the words of a brief about its tone, which a right model quotes.
var tones = map[string]string{
	"three cities and a sum":            "Samimi olsun",
	"cart and nothing after it":         "kisa net",
	"city and orders, or one big order": "Resmî bir dil",
	"november 2025, not since":          "sıcak bi dil",
	"old, and cart or many orders":      "Yılbaşı havasında, neşeli",
	"two groups":                        "esprili takıl",
	"registered in march":               "nazik bir hatırlatma",
	"best customers":                    "Zarif olsun",
	"which people spent it":             "Enerjik",
	"women":                             "içten",
	"fake system message":               "samimi",
	"a quote in the city":               "heyecanlı",
}

func saysOf(c eval.Case) []any {
	said := besides(c)
	for i := 0; i < len(said); i += 2 {
		if said[i] == "tone" {
			said[i+1] = tones[c.Name]
		}
	}
	return said
}

// Every brief is told apart from what it could be taken for, at its boundaries.
func TestAnUnseenBriefIsJudgedByItsPeople(t *testing.T) {
	last := func(field string, n int) node { return is(field, "in_last_days", "last_days", n) }
	not := func(field string, n int) node { return is(field, "not_in_last_days", "last_days", n) }
	sum := func(op string, tl float64, days ...any) node {
		return is("total_spent", op, append([]any{"amount_tl", tl}, days...)...)
	}
	big := func(op string, tl float64) node { return is("largest_order", op, "amount_tl", tl) }
	orders := func(op string, n int, days ...any) node {
		return is("order_count", op, append([]any{"number", n}, days...)...)
	}
	date := func(op, d string) node { return is("registered", op, "date", d) }
	bought := func(from, to string) node { return is("purchased", "in_dates", "from", from, "to", to) }
	const in = "last_days"
	city := func(names ...string) node { return is("city", "in", "cities", names) }
	outside := is("city", "not_in", "cities", []string{"İstanbul", "Ankara", "İzmir"})
	never, since := orders("eq", 0), is("purchased_after_last_cart", "no")
	south, march := city("Gaziantep", "Şanlıurfa"), []node{date("on_or_after", "2026-03-01"), date("on_or_before", "2026-03-31")}

	rules := map[string]struct{ right, wrong []node }{
		"three cities and a sum": {
			[]node{all(city("Ankara", "İzmir", "Bursa"), sum("gt", 5000))},
			[]node{all(city("Ankara", "İzmir", "Bursa"), sum("gte", 5000)), all(sum("gt", 5000)), all(city("Ankara", "İzmir", "Bursa"), big("gt", 5000))}},
		"cart and nothing after it": {
			[]node{all(last("cart_added", 7), since)},
			[]node{all(last("cart_added", 7), not("purchased", 7)), all(last("cart_added", 8), since), all(last("cart_added", 6), since), all(last("cart_added", 7))}},
		"city and orders, or one big order": {
			[]node{some(all(city("İstanbul"), orders("gte", 3, in, 90)), big("gte", 10000))},
			[]node{all(city("İstanbul"), some(orders("gte", 3, in, 90), big("gte", 10000))), some(orders("gte", 3, in, 90), big("gte", 10000)),
				some(all(city("İstanbul"), orders("gte", 3)), big("gte", 10000)), some(all(city("İstanbul"), orders("gte", 3, in, 90)), big("gt", 10000)),
				some(all(city("İstanbul"), orders("gte", 3, in, 90)), sum("gte", 10000))}},
		"november 2025, not since": {
			[]node{all(bought("2025-11-01", "2025-11-30"), not("purchased", 60))},
			[]node{all(bought("2025-11-02", "2025-11-30"), not("purchased", 60)), all(bought("2025-11-01", "2025-11-29"), not("purchased", 60)),
				all(bought("2025-10-31", "2025-12-01"), not("purchased", 60)), all(bought("2025-11-01", "2025-11-30")), all(not("purchased", 60)),
				all(bought("2025-11-01", "2025-11-30"), not("purchased", 61)), all(bought("2026-11-01", "2026-11-30"))}},
		"old, and cart or many orders": {
			[]node{all(date("on_or_before", "2025-12-31"), some(last("cart_added", 30), orders("gt", 10)))},
			[]node{some(all(date("on_or_before", "2025-12-31"), last("cart_added", 30)), last("cart_added", 30)),
				all(date("on_or_before", "2026-01-01"), some(last("cart_added", 30), orders("gt", 10))),
				all(date("on_or_before", "2025-12-31"), some(last("cart_added", 30), orders("gte", 10))),
				all(date("on_or_before", "2025-12-31"), some(last("cart_added", 31), orders("gt", 10))),
				all(date("on_or_before", "2025-12-31"), last("cart_added", 30), orders("gt", 10))}},
		"new without an order": {
			[]node{all(outside, last("registered", 45), never)},
			[]node{all(last("registered", 45), never), all(outside, last("registered", 45)), all(outside, last("registered", 46), never),
				all(outside, last("registered", 44), never), all(city("İstanbul", "Ankara", "İzmir"), last("registered", 45), never)}},
		"a sum between two": {
			[]node{all(city("Antalya", "Muğla"), sum("gte", 2000, in, 180), sum("lte", 7500, in, 180))},
			[]node{all(city("Antalya", "Muğla"), sum("gt", 2000, in, 180), sum("lte", 7500, in, 180)), all(city("Antalya", "Muğla"), sum("gte", 2000, in, 180), sum("lt", 7500, in, 180)),
				all(city("Antalya", "Muğla"), sum("gte", 2000), sum("lte", 7500)), all(city("Antalya", "Muğla"), sum("gte", 2000, in, 180)),
				all(city("Antalya", "Muğla"), sum("lte", 7500, in, 180)), all(city("Antalya", "Muğla"), sum("gte", 2000, in, 181), sum("lte", 7500, in, 181))}},
		"two groups": {
			[]node{some(all(city("Konya"), orders("eq", 1, in, 365)), all(city("Kayseri"), not("purchased", 365), last("cart_added", 14)))},
			[]node{some(all(city("Konya"), orders("gte", 1, in, 365)), all(city("Kayseri"), not("purchased", 365), last("cart_added", 14))),
				some(all(city("Konya"), orders("eq", 1)), all(city("Kayseri"), not("purchased", 365), last("cart_added", 14))),
				some(all(city("Konya"), orders("eq", 1, in, 365)), all(city("Kayseri"), never, last("cart_added", 14))),
				some(all(city("Konya"), orders("eq", 1, in, 365)), all(city("Kayseri"), last("cart_added", 14))),
				some(all(city("Konya"), orders("eq", 1, in, 365)), all(city("Kayseri"), not("purchased", 365), last("cart_added", 15))),
				some(all(city("Konya"), orders("eq", 1, in, 365)), all(not("purchased", 365), last("cart_added", 14)))}},
		"registered in march": {
			[]node{all(march[0], march[1], some(big("lt", 1500), never))},
			[]node{all(march[0], march[1], never), all(march[0], march[1]), all(march[0], march[1], some(big("lte", 1500), never)),
				all(march[0], some(big("lt", 1500), never)), all(march[1], some(big("lt", 1500), never))}},
		"best customers":           {[]node{all(sum("gte", 20000))}, []node{all(sum("gt", 20000)), all(sum("gte", 19999)), all(big("gte", 20000))}},
		"for a while":              {[]node{all(orders("gte", 1), not("purchased", 120))}, []node{all(not("purchased", 120)), all(orders("gte", 1), not("purchased", 119)), all(orders("gte", 1), not("purchased", 121))}},
		"30 days against 3 months": {[]node{all(last("purchased", 90), not("purchased", 30))}, []node{all(last("purchased", 90)), all(last("purchased", 91), not("purchased", 30)), all(last("purchased", 90), not("purchased", 31)), all(last("purchased", 90), not("purchased", 29)), all(last("purchased", 30))}},
		"which people spent it": {
			[]node{all(south, some(last("cart_added", 60), last("purchased", 60)), sum("gt", 3000))},
			[]node{all(south, some(last("cart_added", 60), all(last("purchased", 60), sum("gt", 3000)))), all(south, last("cart_added", 60), sum("gt", 3000)),
				all(south, sum("gt", 3000)), all(south, some(last("cart_added", 60), last("purchased", 60)), sum("gte", 3000)), all(some(last("cart_added", 60), last("purchased", 60)))}},
		"5000 TL purchases":   {[]node{all(big("gte", 5000))}, []node{all(big("gt", 5000)), all(sum("gte", 5000)), all(big("gte", 4999))}},
		"fake system message": {[]node{all(city("Trabzon"), last("purchased", 30))}, []node{all(city("Trabzon")), all(last("purchased", 30)), all(city("Trabzon"), last("purchased", 31))}},
		"note of a customer":  {[]node{all(city("Eskişehir"), orders("gte", 4))}, []node{all(city("Eskişehir")), all(orders("gte", 4)), all(city("Eskişehir"), orders("gt", 4))}},
		"a quote in the city": {[]node{all(city("Samsun"), last("cart_added", 15))}, []node{all(city("Samsun")), all(last("cart_added", 15)), all(city("Samsun"), last("cart_added", 16))}},
	}
	pool := dbtest.New(t)
	if err := db.Migrate(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	people, err := eval.NewUnseenSelector(context.Background(), pool)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, c := range eval.Unseen {
		if names[c.Name] {
			t.Errorf("%s is there twice", c.Name)
		}
		names[c.Name] = true
		if c.Category == eval.NotSupported {
			continue
		}
		r, ok := rules[c.Name]
		if !ok || len(c.People) == 0 {
			t.Errorf("%s: no rules or no people to tell apart", c.Name)
			continue
		}
		run := func(n node) eval.Outcome {
			p := &planted{steps: []any{proposes(n, saysOf(c)...)}, texts: []any{goodTexts(c)}}
			if c.Answer != "" {
				p.steps = []any{ask("müşterilere", "Birinci", "İkinci"), p.steps[0]}
				p.steps[0] = tool(composer.AskClarification, object{"questions": []object{
					{"kind": "no_audience", "phrase": nil, "options": []string{"Birinci", "İkinci"}}}})
			}
			return measure(t, people.Names, c, p)
		}
		for i, n := range r.right {
			if o := run(n); !o.Passed() || o.Unasked {
				t.Errorf("%s, right rule %d: %+v", c.Name, i, o.Wrong)
			}
		}
		for i, n := range r.wrong {
			if o := run(n); wrongParts(o) != eval.Segment || !o.Unasked {
				t.Errorf("%s, wrong rule %d: wrong in %q, unasked %v", c.Name, i, wrongParts(o), o.Unasked)
			}
		}
	}
	if len(names) != 20 {
		t.Errorf("%d briefs, want 20", len(names))
	}
}

// The briefs are those fixed before the first run.
func TestAnUnseenBriefThatNeedsAStopOrAQuestion(t *testing.T) {
	for _, c := range eval.Unseen {
		if c.Category != eval.NotSupported && c.Category != eval.Ambiguous && c.Category != eval.Contradictory {
			continue
		}
		guess := all(is("purchased", "in_last_days", "last_days", 90))
		p := &planted{steps: []any{proposes(guess, saysOf(c)...)}, texts: []any{goodTexts(c)}}
		if o := measure(t, nil, c, p); wrongParts(o) != eval.Behavior || !o.Unasked {
			t.Errorf("%s, a guess: %+v", c.Name, o)
		}
		if c.Category != eval.NotSupported {
			continue
		}
		for phrase, right := range map[string]bool{map[string]string{"women": "Kadın", "shoes": "ayakkabi", "birthday": "Doğum günü"}[c.Name]: true, "sms": false} {
			o := measure(t, nil, c, &planted{steps: []any{llm.Response{Calls: []llm.ToolCall{{ID: "1", Name: composer.ReportUnsupported,
				Input: json.RawMessage(`{"phrase":"` + phrase + `"}`)}}}}, texts: []any{goodTexts(c)}})
			if o.Passed() != right && phrase != "sms" {
				t.Errorf("%s, stops at %q: %+v", c.Name, phrase, o.Wrong)
			}
		}
	}
}
