package db_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/segment"
)

// campaigns returns an empty database, the pool of its owner and a store with
// the rights of the app.
func campaigns(t *testing.T) (*pgxpool.Pool, *db.Store) {
	t.Helper()
	pool := dbtest.New(t)
	if err := db.Migrate(context.Background(), pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return pool, db.NewStore(asApp(t, pool))
}

func create(t *testing.T, store *db.Store, brief string) db.Campaign {
	t.Helper()
	c, err := store.CreateCampaign(context.Background(), brief)
	if err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	return c
}

// everyKind is rules that hold every kind of condition, nested groups and the
// rule for everyone.
func everyKind(t *testing.T) []segment.Rule {
	t.Helper()
	from := calendar.Date{Year: 2025, Month: time.November, Day: 1}
	to := calendar.Date{Year: 2025, Month: time.November, Day: 30}
	cond := func(f segment.Field, op segment.Operator, v segment.Value) segment.Condition {
		return segment.Condition{Field: f, Operator: op, Value: v}
	}
	and := func(children ...segment.Node) segment.Group {
		return segment.Group{Connective: segment.And, Children: children}
	}
	list := []segment.Node{
		cond(segment.City, segment.In, segment.Cities{"İstanbul", "Ankara"}),
		cond(segment.City, segment.NotIn, segment.Cities{"İzmir"}),
		cond(segment.PurchasedAfterLastCart, segment.Yes, nil),
		cond(segment.PurchasedAfterLastCart, segment.No, nil),
		cond(segment.CartAdded, segment.Ever, nil),
		cond(segment.CartAdded, segment.Never, nil),
		cond(segment.Registered, segment.OnOrAfter, from),
		cond(segment.Registered, segment.OnOrBefore, to),
	}
	for _, f := range []segment.Field{segment.CartAdded, segment.Purchased, segment.Registered} {
		for _, op := range []segment.Operator{segment.InLastDays, segment.NotInLastDays} {
			list = append(list, cond(f, op, segment.Number(30)))
		}
	}
	for _, f := range []segment.Field{segment.CartAdded, segment.Purchased} {
		for _, op := range []segment.Operator{segment.InDates, segment.NotInDates} {
			list = append(list, cond(f, op, segment.DateRange{From: &from, To: &to}),
				cond(f, op, segment.DateRange{From: &from}), cond(f, op, segment.DateRange{To: &to}))
		}
	}
	days := 90
	for _, f := range []segment.Field{segment.OrderCount, segment.TotalSpent, segment.LargestOrder, segment.CartCount} {
		for _, op := range []segment.Operator{segment.Greater, segment.AtLeast, segment.Less, segment.AtMost, segment.Equal} {
			recent := cond(f, op, segment.Number(0))
			recent.LastDays = &days
			dated := cond(f, op, segment.Number(10_000_000_000/10_000))
			dated.Dates = &segment.DateRange{From: &from, To: &to}
			list = append(list, cond(f, op, segment.Number(3)), recent, dated)
		}
	}

	rules := []segment.Rule{segment.Everyone()}
	trees := []segment.Group{and(cond(segment.CartAdded, segment.Ever, nil),
		segment.Group{Connective: segment.Or, Children: []segment.Node{
			and(cond(segment.City, segment.In, segment.Cities{"Van"})),
			cond(segment.OrderCount, segment.Equal, segment.Number(0)),
		}})}
	for _, c := range list {
		trees = append(trees, and(c))
	}
	for _, tree := range trees {
		rule, err := segment.New(tree)
		if err != nil {
			t.Fatalf("%+v: %v", tree, err)
		}
		rules = append(rules, rule)
	}
	return rules
}

// Test 24.
func TestAStoredRuleIsReadBackAsItWas(t *testing.T) {
	ctx := context.Background()
	_, store := campaigns(t)
	for _, rule := range everyKind(t) {
		created := create(t, store, "a brief")
		err := store.FinishAttempt(ctx, created.ID, created.Attempt, db.Outcome{State: db.Ready, Rule: rule})
		if err != nil {
			t.Fatalf("finish with %+v: %v", rule.Describe(), err)
		}
		read, err := store.Campaign(ctx, created.ID)
		if err != nil {
			t.Fatalf("read %+v: %v", rule.Describe(), err)
		}
		want, _ := rule.Root()
		got, ok := read.Rule.Root()
		if !ok || !reflect.DeepEqual(got, want) || read.Rule.IsEveryone() != rule.IsEveryone() {
			t.Errorf("got %+v, want %+v", got, want)
		}
		if read.State != db.Ready || read.Brief != "a brief" || read.ID != created.ID || read.Interrupted {
			t.Errorf("got %+v", read)
		}
	}
}

// Test 24: the other states, and the list.
func TestCampaignsAreListedWithTheirState(t *testing.T) {
	ctx := context.Background()
	_, store := campaigns(t)
	first := create(t, store, "first")
	if first.State != db.Preparing || first.Attempt != 1 || first.Brief != "first" || first.CreatedAt.IsZero() {
		t.Errorf("a new campaign: %+v", first)
	}
	second := create(t, store, "second")
	err := store.FinishAttempt(ctx, second.ID, 1, db.Outcome{State: db.Question, Message: "Hangisi?"})
	if err != nil {
		t.Fatal(err)
	}
	read, err := store.Campaign(ctx, second.ID)
	if _, ok := read.Rule.Root(); err != nil || ok || read.State != db.Question || read.Message != "Hangisi?" {
		t.Errorf("got %+v, %v", read, err)
	}
	list, err := store.Campaigns(ctx)
	if err != nil || len(list) != 2 || list[0].ID != second.ID || list[1].ID != first.ID ||
		list[1].Brief != "first" || list[1].State != db.Preparing || list[0].State != db.Question {
		t.Errorf("got %+v, %v", list, err)
	}
	if _, err := store.Campaign(ctx, second.ID+100); !errors.Is(err, db.ErrNoCampaign) {
		t.Errorf("an unknown campaign: %v", err)
	}
}

// Test 25.
func TestADamagedRuleSelectsNobody(t *testing.T) {
	ctx := context.Background()
	owner, store := campaigns(t)
	c := create(t, store, "a brief")
	damage := func(rule string) {
		t.Helper()
		_, err := owner.Exec(ctx, "UPDATE campaigns SET state = 'ready', rule = $1::jsonb WHERE id = $2", rule, c.ID)
		if err != nil {
			t.Fatalf("%s: %v", rule, err)
		}
	}
	const city = `{"field":"city","operator":"in","cities":["İzmir"]}`
	const root = `{"connective":"and","children":[` + city + `]}`

	damage(`{"version":1,"root":` + root + `}`)
	if read, err := store.Campaign(ctx, c.ID); err != nil || read.Rule.IsEveryone() {
		t.Fatalf("the undamaged rule: %v", err)
	}
	for _, rule := range []string{
		`{"version":2,"root":` + root + `}`,
		`{"root":` + root + `}`,
		`{"version":1,"root":` + root + `,"note":1}`,
		`{"version":1,"root":{"connective":"and","children":[]}}`,
		`{"version":1,"root":{"connective":"and"}}`,
		`{"version":1,"root":{"connective":"and","children":[` + city + `,null]}}`,
		`{"version":1,"root":{"connective":"and","children":[{"connective":"or","children":[]}]}}`,
		`{"version":1,"root":{"connective":"and","children":[{"field":"city","operator":"in","cities":["Londra"]}]}}`,
		`{"version":1,"root":{"connective":"and","children":[{"field":"age","operator":"in","cities":["İzmir"]}]}}`,
		`{"version":1,"root":{"connective":"and","children":[{"field":"city","operator":"in","cities":["İzmir"],"number":1}]}}`,
		`{"version":1,"root":{"connective":"and","children":[{"field":"city","operator":"in","cities":["İzmir"],"age":1}]}}`,
		`{"version":1,"root":{"field":"city","operator":"in","cities":["İzmir"]}}`,
		`{"version":1,"everyone":true,"root":` + root + `}`,
		`{"version":1,"everyone":false}`,
		`{"version":1,"root":null}`,
		`{"version":1}`,
		`[]`,
		`null`,
		`{}`,
	} {
		damage(rule)
		read, err := store.Campaign(ctx, c.ID)
		if !errors.Is(err, db.ErrDamagedRule) {
			t.Errorf("%s: %v, want a damaged rule", rule, err)
		}
		if _, ok := read.Rule.Root(); ok || read.Rule.IsEveryone() {
			t.Errorf("%s: there is a rule", rule)
		}
		if _, err := store.CountRecipients(ctx, read.Rule, time.Now()); err == nil {
			t.Errorf("%s: its rule can be counted", rule)
		}
		if list, err := store.Campaigns(ctx); err != nil || len(list) != 1 {
			t.Errorf("%s: list %+v, %v", rule, list, err)
		}
	}
}

// Test 26.
func TestTheAppMayOnlyAddABriefAndItsResults(t *testing.T) {
	ctx := context.Background()
	owner, _ := campaigns(t)
	app := asApp(t, owner)
	for _, statement := range []string{
		"INSERT INTO campaigns (brief) VALUES ('a brief')",
		"SELECT * FROM campaigns",
		`UPDATE campaigns SET state = 'question', message = 'm', rule = NULL, attempt = 2,
			attempt_ends_at = now()`,
	} {
		if _, err := app.Exec(ctx, statement); err != nil {
			t.Errorf("%s: %v", statement, err)
		}
	}
	for _, statement := range []string{
		"INSERT INTO campaigns (brief, state) VALUES ('b', 'failed')",
		"INSERT INTO campaigns (brief, attempt) VALUES ('b', 7)",
		"INSERT INTO campaigns (brief, attempt_ends_at) VALUES ('b', now() + interval '1 year')",
		"INSERT INTO campaigns (brief, message) VALUES ('b', 'm')",
		"INSERT INTO campaigns (brief, created_at) VALUES ('b', now())",
		"INSERT INTO campaigns (id, brief) OVERRIDING SYSTEM VALUE VALUES (99, 'b')",
		"UPDATE campaigns SET brief = 'another'",
		"UPDATE campaigns SET created_at = now()",
		"UPDATE campaigns SET id = DEFAULT",
		"DELETE FROM campaigns",
		"TRUNCATE campaigns",
		"DROP TABLE campaigns",
		"ALTER TABLE campaigns ADD COLUMN x int",
	} {
		_, err := app.Exec(ctx, statement)
		var refused *pgconn.PgError
		if !errors.As(err, &refused) || refused.Code != "42501" {
			t.Errorf("%s: %v, want it refused", statement, err)
		}
	}
}
