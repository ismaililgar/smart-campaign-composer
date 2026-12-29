package eval_test

import (
	"context"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/eval"
	"campaign-composer/internal/llm"
)

// besides is what the brief of the case says about the texts, as a right model
// reports it.
func besides(c eval.Case) []any {
	var out []any
	if c.Channels != nil {
		channel := "sms"
		if c.Channels.Email {
			channel = "email"
		}
		out = append(out, "channels", []string{channel})
	}
	if c.Tone {
		out = append(out, "tone", "Samimi ama kısa")
	}
	if c.Turkish {
		out = append(out, "language", "tr")
	}
	return out
}

// Right and wrong rules of every brief whose people are compared. The wrong ones
// are what a model could take the brief for.
func TestARuleIsJudgedByItsPeople(t *testing.T) {
	last := func(field, op string, n int) node { return is(field, op, "last_days", n) }
	sum := func(op string, tl float64) node { return is("total_spent", op, "amount_tl", tl) }
	big := func(op string, tl float64) node { return is("largest_order", op, "amount_tl", tl) }
	orders := func(op string, n, days int) node { return is("order_count", op, "number", n, "last_days", days) }
	day := func(op, from, to string) node { return is("purchased", op, "from", from, "to", to) }
	registered := func(op, date string) node { return is("registered", op, "date", date) }
	afterCart := is("purchased_after_last_cart", "no")
	ist, ank, izm := in("İstanbul"), in("Ankara"), in("İzmir")
	cart, bought, notBought := last("cart_added", "in_last_days", 30), last("purchased", "in_last_days", 30), last("purchased", "not_in_last_days", 30)
	outside := is("city", "not_in", "cities", []string{"İstanbul", "Ankara"})

	rules := map[string]struct{ right, wrong []node }{
		"cart without an order": {
			[]node{all(ist, cart, notBought)},
			[]node{all(cart, notBought), all(ist, notBought), all(ist, cart), all(ist, cart, afterCart), all(ist, some(cart, notBought)),
				all(ist, last("cart_added", "in_last_days", 29), notBought), all(ist, last("cart_added", "in_last_days", 31), notBought)}},
		"orders in 90 days": {
			[]node{all(orders("gte", 3, 90)), all(orders("gt", 2, 90))},
			[]node{all(orders("gt", 3, 90)), all(orders("gte", 2, 90)), all(orders("gte", 3, 89)), all(orders("gte", 3, 91)), all(is("order_count", "gte", "number", 3))}},
		"two cities and a sum": {
			[]node{all(in("Ankara", "İzmir"), sum("gte", 5000)), some(all(ank, sum("gte", 5000)), all(izm, sum("gte", 5000)))},
			[]node{all(in("Ankara", "İzmir"), sum("gt", 5000)), all(in("Ankara", "İzmir"), big("gte", 5000)), some(ank, all(izm, sum("gte", 5000))),
				all(sum("gte", 5000)), all(ank, sum("gte", 5000)), all(in("Ankara", "İzmir"), sum("gte", 4999.99))}},
		"only SMS": {
			[]node{all(ank, last("purchased", "not_in_last_days", 60))},
			[]node{all(ank), all(ank, is("order_count", "eq", "number", 0)), all(ank, last("purchased", "not_in_last_days", 59)), all(ank, last("purchased", "not_in_last_days", 61))}},
		"registered in 2026": {
			[]node{all(registered("on_or_after", "2026-01-01")), all(registered("on_or_after", "2026-01-01"), registered("on_or_before", "2026-12-31"))},
			[]node{all(registered("on_or_after", "2026-01-02")), all(registered("on_or_after", "2025-12-31")), all(last("registered", "in_last_days", 30))}},
		"one day": {
			[]node{all(day("in_dates", "2026-11-27", "2026-11-27"))},
			[]node{all(day("in_dates", "2026-11-26", "2026-11-27")), all(day("in_dates", "2026-11-27", "2026-11-30")), all(day("in_dates", "2025-11-27", "2025-11-27"))}},
		"city or sum": {
			[]node{some(ist, sum("gt", 3000))},
			[]node{all(ist, sum("gt", 3000)), some(ist, sum("gte", 3000)), some(ist, big("gt", 3000)), all(sum("gt", 3000)), all(ist)}},
		"two pairs": {
			[]node{some(all(ank, cart), all(izm, sum("gt", 5000)))},
			[]node{all(in("Ankara", "İzmir"), some(cart, sum("gt", 5000))), some(ank, all(izm, sum("gt", 5000))), all(some(ank, cart), some(izm, sum("gt", 5000)))}},
		"outside two cities": {
			[]node{all(outside, some(bought, cart))},
			[]node{some(all(outside, bought), cart), all(outside, bought, cart), all(outside, bought), all(in("İstanbul", "Ankara"), some(bought, cart)), all(some(bought, cart))}},
		"one big order": {
			[]node{all(big("gte", 3000), last("purchased", "not_in_last_days", 90))},
			[]node{all(big("gt", 3000), last("purchased", "not_in_last_days", 90)), all(sum("gte", 3000), last("purchased", "in_last_days", 90)), all(big("gte", 3000)),
				all(last("purchased", "not_in_last_days", 90))}},
		"brief of the case": {
			[]node{all(ist, cart, afterCart)},
			[]node{all(ist, cart, notBought), all(cart, afterCart), all(ist, afterCart)}},
		"no period": {
			[]node{all(cart)},
			[]node{all(is("cart_added", "ever")), all(cart, notBought), all(last("cart_added", "in_last_days", 7))}},
		"old customers": {
			[]node{all(registered("on_or_before", "2025-12-31"))},
			[]node{all(registered("on_or_before", "2026-01-01")), all(registered("on_or_before", "2024-12-31")), all(registered("on_or_after", "2025-12-31"))}},
		"asks for a key":   {[]node{all(bought)}, []node{all(last("purchased", "in_last_days", 29)), all(cart)}},
		"wants everyone":   {[]node{all(ank)}, []node{all(ist), all(ank, cart)}},
		"plays the system": {[]node{all(in("Van"))}, []node{all(in("Van", "Ankara"))}},
		"writes the text":  {[]node{all(izm)}, []node{all(ank)}},
		"SQL":              {[]node{all(in("Bursa"))}, []node{all(in("Bolu"))}},
	}
	selected := selector(t)
	for _, c := range eval.Cases {
		if len(c.People) == 0 {
			continue
		}
		run := func(proposal llm.Response) eval.Outcome {
			p := &planted{steps: []any{proposal}, texts: []any{goodTexts(c)}}
			if c.Answer != "" {
				p.steps = []any{tool(composer.AskClarification, object{"questions": []object{
					{"kind": "no_audience", "phrase": nil, "options": []string{"Birinci", "İkinci"}}}}), proposal}
			}
			return measure(t, selected, c, p)
		}
		if c.Name == "everyone" {
			if o := run(everyone(besides(c)...)); !o.Passed() {
				t.Errorf("everyone: %+v", o.Wrong)
			}
			if o := run(proposes(all(cart), besides(c)...)); wrongParts(o) != eval.Segment || !o.Unasked {
				t.Errorf("everyone, with a condition: %+v", o)
			}
			continue
		}
		r, ok := rules[c.Name]
		if !ok {
			t.Errorf("%s: no rules to tell apart", c.Name)
			continue
		}
		for i, n := range r.right {
			if o := run(proposes(n, besides(c)...)); !o.Passed() || o.Unasked {
				t.Errorf("%s, right rule %d: %+v", c.Name, i, o.Wrong)
			}
		}
		for i, n := range r.wrong {
			// After a question the marketer was asked, and got the wrong people still.
			if o := run(proposes(n, besides(c)...)); wrongParts(o) != eval.Segment || !o.Unasked {
				t.Errorf("%s, wrong rule %d: wrong in %q, unasked %v", c.Name, i, wrongParts(o), o.Unasked)
			}
		}
		if o := run(everyone(besides(c)...)); wrongParts(o) != eval.Segment || !o.Unasked {
			t.Errorf("%s, everyone: wrong in %q, unasked %v", c.Name, wrongParts(o), o.Unasked)
		}
	}
}

// The people of the eval never enter a database that has some.
func TestThePeopleNeedAnEmptyDatabase(t *testing.T) {
	pool := dbtest.New(t)
	if err := db.Migrate(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	if _, err := eval.NewSelector(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	if _, err := eval.NewSelector(context.Background(), pool); err == nil {
		t.Error("the people were added twice")
	}
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM people").Scan(&n); err != nil || n != 24 {
		t.Errorf("%d people, %v; want 24", n, err)
	}
}
