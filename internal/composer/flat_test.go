package composer_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/composer"
	"campaign-composer/internal/segment"
)

// item is one item of a flat list, as the LLM writes it.
type item map[string]any

func group(id string, parent any, connective string) item {
	return item{"id": id, "parent": parent, "connective": connective}
}

func condition(id string, parent any, field segment.Field, op segment.Operator, values item) item {
	it := item{"id": id, "parent": parent, "field": field, "operator": op}
	maps.Copy(it, values)
	return it
}

// valueKeys are the keys an item holds a value in.
var valueKeys = []string{"cities", "number", "amount_tl", "date", "from", "to", "last_days"}

// strict writes every item with every key, null where it has no value, as a
// strict schema makes a model do.
func strict(items []item) []item {
	out := make([]item, len(items))
	for i, it := range items {
		full := item{"id": nil, "parent": nil, "connective": nil, "field": nil, "operator": nil}
		for _, key := range valueKeys {
			full[key] = nil
		}
		maps.Copy(full, it)
		out[i] = full
	}
	return out
}

func list(t *testing.T, everyone bool, items ...item) json.RawMessage {
	t.Helper()
	if items == nil {
		items = []item{}
	}
	input, err := json.Marshal(map[string]any{"everyone": everyone, "items": items})
	if err != nil {
		t.Fatal(err)
	}
	return input
}

// accepted returns the tree of the rule in input.
func accepted(t *testing.T, input json.RawMessage) segment.Group {
	t.Helper()
	rule, problems := composer.ParseRule(input)
	root, ok := rule.Root()
	if len(problems) != 0 || !ok {
		t.Fatalf("%s: rejected: %+v", input, problems)
	}
	return root
}

// rejected fails unless input gives no rule and a problem of code on the item.
func rejected(t *testing.T, input json.RawMessage, id, code string) {
	t.Helper()
	rule, problems := composer.ParseRule(input)
	if _, ok := rule.Root(); ok {
		t.Errorf("%s: accepted, want %s on %q", input, code, id)
		return
	}
	for _, p := range problems {
		if p.Item == id && p.Code == code {
			if p.Message == "" {
				t.Errorf("%s: %s on %q has no message", input, code, id)
			}
			return
		}
	}
	t.Errorf("%s: got %+v, want %s on %q", input, problems, code, id)
}

// constants returns the values of the constants of a type of package segment.
func constants(t *testing.T, kind string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "../segment/segment.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var values []string
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		if name, ok := spec.Type.(*ast.Ident); ok && name.Name == kind {
			value, err := strconv.Unquote(spec.Values[0].(*ast.BasicLit).Value)
			if err != nil {
				t.Fatal(err)
			}
			values = append(values, value)
		}
		return true
	})
	if len(values) == 0 {
		t.Fatalf("no constants of %s", kind)
	}
	return values
}

var (
	day         = calendar.Date{Year: 2025, Month: time.November, Day: 5}
	lastDay     = calendar.Date{Year: 2025, Month: time.November, Day: 30}
	comparisons = []segment.Operator{segment.Greater, segment.AtLeast, segment.Less, segment.AtMost, segment.Equal}
)

// pair is one field with one operator, the value it is written with and the
// value of the rule.
type pair struct {
	field segment.Field
	op    segment.Operator
	in    item
	value segment.Value
}

// pairs is every field with every operator it allows.
func pairs() []pair {
	all := []pair{
		{segment.City, segment.In, item{"cities": []string{"İstanbul", "Ankara"}}, segment.Cities{"İstanbul", "Ankara"}},
		{segment.City, segment.NotIn, item{"cities": []string{"İzmir"}}, segment.Cities{"İzmir"}},
		{segment.PurchasedAfterLastCart, segment.Yes, item{}, nil},
		{segment.PurchasedAfterLastCart, segment.No, item{}, nil},
		{segment.CartAdded, segment.Ever, item{}, nil},
		{segment.CartAdded, segment.Never, item{}, nil},
		{segment.Registered, segment.OnOrAfter, item{"date": "2025-11-05"}, day},
		{segment.Registered, segment.OnOrBefore, item{"date": "2025-11-05"}, day},
	}
	for _, f := range []segment.Field{segment.CartAdded, segment.Purchased, segment.Registered} {
		for _, op := range []segment.Operator{segment.InLastDays, segment.NotInLastDays} {
			all = append(all, pair{f, op, item{"last_days": 30}, segment.Number(30)})
		}
	}
	for _, f := range []segment.Field{segment.CartAdded, segment.Purchased} {
		for _, op := range []segment.Operator{segment.InDates, segment.NotInDates} {
			all = append(all, pair{f, op, item{"from": "2025-11-05", "to": "2025-11-30"},
				segment.DateRange{From: &day, To: &lastDay}})
		}
	}
	for _, op := range comparisons {
		all = append(all,
			pair{segment.OrderCount, op, item{"number": 3}, segment.Number(3)},
			pair{segment.CartCount, op, item{"number": 3}, segment.Number(3)},
			pair{segment.TotalSpent, op, item{"amount_tl": 500}, segment.Number(50_000)},
			pair{segment.LargestOrder, op, item{"amount_tl": 500}, segment.Number(50_000)})
	}
	return all
}

func isTotal(f segment.Field) bool {
	return f == segment.OrderCount || f == segment.CartCount || f == segment.TotalSpent || f == segment.LargestOrder
}

// single returns the tree of a rule with one condition.
func single(c segment.Condition) segment.Group {
	return segment.Group{Connective: segment.And, Children: []segment.Node{c}}
}

// Test 5: the list of the cases below is checked against what segment allows.
func TestEveryFieldWithEveryOperator(t *testing.T) {
	covered := map[string]bool{}
	for _, p := range pairs() {
		covered[string(p.field)+" "+string(p.op)] = true
	}
	for _, f := range constants(t, "Field") {
		for _, op := range constants(t, "Operator") {
			_, err := segment.New(single(segment.Condition{Field: segment.Field(f), Operator: segment.Operator(op)}))
			violations, _ := err.(segment.Violations)
			allowed := len(violations) == 0 || violations[0].Code != segment.CodeInvalidOperator
			if allowed != covered[f+" "+op] {
				t.Errorf("%s %s: allowed %v, covered %v", f, op, allowed, covered[f+" "+op])
			}
		}
	}

	for _, p := range pairs() {
		items := []item{group("g", nil, "and"), condition("c", "g", p.field, p.op, p.in)}
		want := segment.Condition{Field: p.field, Operator: p.op, Value: p.value}
		for _, input := range []json.RawMessage{list(t, false, items...), list(t, false, strict(items)...)} {
			if got := accepted(t, input); !reflect.DeepEqual(got, single(want)) {
				t.Errorf("%s: got %+v, want %+v", input, got, single(want))
			}
		}
		if !isTotal(p.field) {
			continue
		}
		for _, period := range []struct {
			in    item
			days  *int
			dates *segment.DateRange
		}{
			{item{"last_days": 90}, new(90), nil},
			{item{"from": "2025-11-05", "to": "2025-11-30"}, nil, &segment.DateRange{From: &day, To: &lastDay}},
			{item{"from": "2025-11-05"}, nil, &segment.DateRange{From: &day}},
			{item{"to": "2025-11-30"}, nil, &segment.DateRange{To: &lastDay}},
		} {
			values := maps.Clone(p.in)
			maps.Copy(values, period.in)
			want.LastDays, want.Dates = period.days, period.dates
			input := list(t, false, strict([]item{group("g", nil, "and"), condition("c", "g", p.field, p.op, values)})...)
			if got := accepted(t, input); !reflect.DeepEqual(got, single(want)) {
				t.Errorf("%s: got %+v, want %+v", input, got, single(want))
			}
		}
	}
}

// Test 5: nested groups, children in the order of the list, wherever the parent
// stands in it.
func TestNestedGroups(t *testing.T) {
	input := list(t, false,
		condition("a", "root", segment.City, segment.In, item{"cities": []string{"İzmir"}}),
		group("or", "root", "or"),
		condition("b", "and", segment.CartAdded, segment.Ever, nil),
		group("root", nil, "and"),
		group("and", "or", "and"),
		condition("c", "or", segment.OrderCount, segment.AtLeast, item{"number": 3}),
	)
	want := segment.Group{Connective: segment.And, Children: []segment.Node{
		segment.Condition{Field: segment.City, Operator: segment.In, Value: segment.Cities{"İzmir"}},
		segment.Group{Connective: segment.Or, Children: []segment.Node{
			segment.Group{Connective: segment.And, Children: []segment.Node{
				segment.Condition{Field: segment.CartAdded, Operator: segment.Ever},
			}},
			segment.Condition{Field: segment.OrderCount, Operator: segment.AtLeast, Value: segment.Number(3)},
		}},
	}}
	if got := accepted(t, input); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Test 6.
func TestAListThatIsNoTreeIsRejected(t *testing.T) {
	city := item{"cities": []string{"İzmir"}}
	c := func(id string, parent any) item { return condition(id, parent, segment.City, segment.In, city) }
	root := group("r", nil, "and")
	for _, k := range []struct {
		items    []item
		id, code string
	}{
		{[]item{root, c("c", "r"), group("s", nil, "and"), c("d", "s")}, "s", "several_roots"},
		{[]item{group("a", "b", "and"), group("b", "a", "and")}, "", "no_root"},
		{[]item{root, c("c", "r"), group("a", "b", "and"), group("b", "a", "and")}, "a", "cycle"},
		{[]item{root, c("c", "r"), group("a", "a", "and")}, "a", "cycle"},
		{[]item{root, c("c", "gone")}, "c", "missing_parent"},
		{[]item{root, c("c", "r"), c("d", "c")}, "d", "parent_not_group"},
		{[]item{c("c", nil)}, "c", "root_not_group"},
		{[]item{root, c("c", "r"), c("c", "r")}, "c", "duplicate_id"},
		{[]item{root, c("", "r")}, "", "invalid_id"},
	} {
		rejected(t, list(t, false, k.items...), k.id, k.code)
	}
}

// Test 7: nothing is dropped.
func TestAKeyThatDoesNotBelongIsRejected(t *testing.T) {
	root := group("g", nil, "and")
	samples := item{"cities": []string{"İzmir"}, "number": 500, "amount_tl": 500,
		"date": "2025-11-05", "from": "2025-11-05", "to": "2025-11-30", "last_days": 30}
	for _, p := range pairs() {
		belongs := func(key string) bool {
			if _, ok := p.in[key]; ok {
				return true
			}
			return isTotal(p.field) && (key == "from" || key == "to" || key == "last_days")
		}
		for _, key := range valueKeys {
			if belongs(key) {
				continue
			}
			// Beside its own value, so this is also the case of two values.
			values := maps.Clone(p.in)
			values[key] = samples[key]
			rejected(t, list(t, false, root, condition("c", "g", p.field, p.op, values)), "c", "unexpected_key")
		}
		if len(p.in) > 0 {
			rejected(t, list(t, false, root, condition("c", "g", p.field, p.op, nil)), "c", "missing_value")
		}
		if isTotal(p.field) {
			values := maps.Clone(p.in)
			values["last_days"], values["from"] = 30, "2025-11-05"
			rejected(t, list(t, false, root, condition("c", "g", p.field, p.op, values)), "c",
				string(segment.CodeConflictingPeriod))
		}
	}

	city := condition("c", "g", segment.City, segment.In, item{"cities": []string{"İzmir"}})
	keys := maps.Clone(samples)
	keys["field"], keys["operator"] = "city", "in"
	for key, value := range keys {
		g := group("g", nil, "and")
		g[key] = value
		rejected(t, list(t, false, g, city), "g", "unexpected_key")
	}
	// Neither a group nor a condition.
	rejected(t, list(t, false, root, city, item{"id": "x", "parent": "g"}), "x", "invalid_item")

	valid := string(list(t, false, root, city))
	rejected(t, list(t, false, root, city, item{"id": "x", "parent": "g", "age": 3}), "", "invalid_input")
	for _, input := range []string{
		valid + "{}",
		valid + " and more",
		`{"everyone":false,"items":[],"limit":10}`,
		`{"everyone":false,"items":[{"id":"g","parent":null,"connective":"and","number":5,"number":null}]}`,
		`{"everyone":false,"items":[{"id":"g","Parent":null,"connective":"and"}]}`,
		`{"everyone":false,"items":"none"}`,
		`[]`,
		``,
	} {
		rejected(t, json.RawMessage(input), "", "invalid_input")
	}
	for key, value := range map[string]string{
		"number": `"3"`, "last_days": `1.5`, "cities": `"İzmir"`, "amount_tl": `"500"`, "date": `5`,
	} {
		input := `{"everyone":false,"items":[{"id":"g","parent":null,"connective":"and"},` +
			`{"id":"c","parent":"g","field":"order_count","operator":"eq","` + key + `":` + value + `}]}`
		if rule, problems := composer.ParseRule(json.RawMessage(input)); len(problems) == 0 || rule.IsEveryone() {
			t.Errorf("%s as %s: accepted", key, value)
		}
	}
	for _, date := range []string{"2025-02-30", "05.11.2025", "2025-11-05T10:00:00Z", ""} {
		rejected(t, list(t, false, root, condition("c", "g", segment.Registered, segment.OnOrAfter, item{"date": date})),
			"c", "invalid_value")
	}
}

// Test 8.
func TestAmountsInLira(t *testing.T) {
	input := func(amount string) json.RawMessage {
		return json.RawMessage(`{"everyone":false,"items":[{"id":"g","parent":null,"connective":"and"},` +
			`{"id":"c","parent":"g","field":"total_spent","operator":"gte","amount_tl":` + amount + `}]}`)
	}
	for amount, cents := range map[string]segment.Number{
		"0": 0, "500": 50_000, "10.55": 1_055, "10.5": 1_050, "0.01": 1, "100000000": 10_000_000_000,
	} {
		want := single(segment.Condition{Field: segment.TotalSpent, Operator: segment.AtLeast, Value: cents})
		if got := accepted(t, input(amount)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s lira: got %+v, want %d cents", amount, got, cents)
		}
	}
	for _, amount := range []string{"10.555", "1e9", "5E2", "-1", "1e1000000000"} {
		rejected(t, input(amount), "c", "invalid_value")
	}
	for _, amount := range []string{"100000000.01", "999999999999999999999999"} {
		rejected(t, input(amount), "c", "invalid_value")
	}
}

// Test 9.
func TestEveryone(t *testing.T) {
	for _, input := range []string{`{"everyone":true,"items":[]}`, `{"everyone":true,"items":null}`} {
		rule, problems := composer.ParseRule(json.RawMessage(input))
		if len(problems) != 0 || !rule.IsEveryone() {
			t.Errorf("%s: %+v, everyone %v", input, problems, rule.IsEveryone())
		}
	}
	rejected(t, list(t, true, group("g", nil, "and"), condition("c", "g", segment.CartAdded, segment.Ever, nil)),
		"", "items_with_everyone")
	rejected(t, list(t, false), "", "empty_list")
}

// Test 10.
func TestViolationsNameTheItem(t *testing.T) {
	input := list(t, false,
		group("root", nil, "and"),
		group("middle", "root", "or"),
		condition("first", "middle", segment.City, segment.In, item{"cities": []string{"İzmir"}}),
		group("inner", "middle", "xor"),
		condition("city", "inner", segment.City, segment.In, item{"cities": []string{"Londra"}}),
		condition("days", "inner", segment.Purchased, segment.InLastDays, item{"last_days": 0}),
		condition("field", "inner", "age", segment.AtLeast, item{"number": 3}),
		condition("operator", "inner", segment.City, segment.AtLeast, item{"number": 3}),
		group("empty", "root", "and"),
		group("deep", "inner", "and"),
		condition("deeper", "deep", segment.CartAdded, segment.Ever, nil),
	)
	for id, code := range map[string]segment.Code{
		"inner": segment.CodeUnknownConnective, "city": segment.CodeInvalidValue, "days": segment.CodeInvalidValue,
		"field": segment.CodeUnknownField, "operator": segment.CodeInvalidOperator,
		"empty": segment.CodeEmptyGroup, "deep": segment.CodeTooDeep,
	} {
		rejected(t, input, id, string(code))
	}
	rejected(t, list(t, false, group("lonely", nil, "and")), "lonely", string(segment.CodeEmptyGroup))
}

// Test 11.
func TestRulesBuiltAtTheSameTimeDoNotMix(t *testing.T) {
	cities := []string{"Ankara", "İzmir", "İstanbul", "Van", "Bursa", "Konya", "Muş", "Rize"}
	var wg sync.WaitGroup
	for i := range 64 {
		city := cities[i%len(cities)]
		days := i + 1
		input := list(t, false,
			group("g", nil, "and"),
			condition("c", "g", segment.City, segment.In, item{"cities": []string{city}}),
			condition("d", "g", segment.Purchased, segment.InLastDays, item{"last_days": days}),
		)
		want := segment.Group{Connective: segment.And, Children: []segment.Node{
			segment.Condition{Field: segment.City, Operator: segment.In, Value: segment.Cities{city}},
			segment.Condition{Field: segment.Purchased, Operator: segment.InLastDays, Value: segment.Number(days)},
		}}
		wg.Go(func() {
			for range 200 {
				rule, problems := composer.ParseRule(input)
				root, ok := rule.Root()
				if !ok || !reflect.DeepEqual(root, want) {
					t.Errorf("%s %d: got %+v %+v", city, days, root, problems)
					return
				}
			}
		})
	}
	wg.Wait()
}
