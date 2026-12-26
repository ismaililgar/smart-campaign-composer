package segment_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/person"
	"campaign-composer/internal/segment"
)

func and(children ...segment.Node) segment.Group {
	return segment.Group{Connective: segment.And, Children: children}
}

func or(children ...segment.Node) segment.Group {
	return segment.Group{Connective: segment.Or, Children: children}
}

func cond(f segment.Field, op segment.Operator, v segment.Value) segment.Condition {
	return segment.Condition{Field: f, Operator: op, Value: v}
}

func period(f segment.Field, op segment.Operator, v segment.Value, days int) segment.Condition {
	return segment.Condition{Field: f, Operator: op, Value: v, LastDays: &days}
}

// Test 1: every field with every operator it allows.
func TestNewAcceptsEveryFieldAndOperator(t *testing.T) {
	cases := []segment.Condition{
		cond(segment.City, segment.In, segment.Cities{"İstanbul", "Ankara"}),
		cond(segment.City, segment.NotIn, segment.Cities{"İzmir"}),
		cond(segment.CartAdded, segment.InLastDays, segment.Number(30)),
		cond(segment.CartAdded, segment.NotInLastDays, segment.Number(30)),
		cond(segment.Purchased, segment.InLastDays, segment.Number(30)),
		cond(segment.Purchased, segment.NotInLastDays, segment.Number(30)),
		cond(segment.PurchasedAfterLastCart, segment.Yes, nil),
		cond(segment.PurchasedAfterLastCart, segment.No, nil),
		cond(segment.Registered, segment.OnOrAfter, calendar.Date{Year: 2026, Month: time.January, Day: 1}),
		cond(segment.Registered, segment.OnOrBefore, calendar.Date{Year: 2026, Month: time.January, Day: 1}),
		cond(segment.Registered, segment.InLastDays, segment.Number(90)),
		cond(segment.Registered, segment.NotInLastDays, segment.Number(90)),
	}
	for _, f := range []segment.Field{segment.OrderCount, segment.TotalSpent} {
		for _, op := range []segment.Operator{segment.Greater, segment.AtLeast, segment.Less, segment.AtMost, segment.Equal} {
			cases = append(cases, cond(f, op, segment.Number(3)), period(f, op, segment.Number(3), 30))
		}
	}
	for _, c := range cases {
		if _, err := segment.New(and(c)); err != nil {
			t.Errorf("%s %s %v (period %v): %v", c.Field, c.Operator, c.Value, c.LastDays != nil, err)
		}
	}
}

// violations returns the "path code" of every violation New reports.
func violations(t *testing.T, root segment.Group) []string {
	t.Helper()
	_, err := segment.New(root)
	if err == nil {
		return nil
	}
	var all segment.Violations
	if !errors.As(err, &all) {
		t.Fatalf("got %T %v, want segment.Violations", err, err)
	}
	var got []string
	for _, v := range all {
		got = append(got, fmt.Sprint(v.Path, " ", v.Code))
	}
	return got
}

type invalidCase struct {
	name string
	root segment.Group
	want []string // "[path] code"
}

func checkInvalid(t *testing.T, cases []invalidCase) {
	t.Helper()
	for _, c := range cases {
		if got := violations(t, c.root); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

var valid = cond(segment.Purchased, segment.InLastDays, segment.Number(30))

// Test 4.
func TestNewRejectsBrokenStructure(t *testing.T) {
	checkInvalid(t, []invalidCase{
		{"empty root", and(), []string{"[] empty_group"}},
		{"empty inner group", and(valid, or()), []string{"[1] empty_group"}},
		{"unknown connective", and(segment.Group{Connective: "xor", Children: []segment.Node{valid}}), []string{"[0] unknown_connective"}},
		{"no connective", segment.Group{Children: []segment.Node{valid}}, []string{"[] unknown_connective"}},
		{"nil node", and(valid, nil), []string{"[1] invalid_node"}},
		{"pointer node", and(&valid), []string{"[0] invalid_node"}},
	})
}

// Test 5.
func TestNewRejectsUnknownFieldsAndOperators(t *testing.T) {
	checkInvalid(t, []invalidCase{
		{"unknown field", and(cond("gender", segment.In, segment.Cities{"İzmir"})), []string{"[0] unknown_field"}},
		{"no field", and(valid, cond("", segment.Yes, nil)), []string{"[1] unknown_field"}},
		{"operator of another field", and(cond(segment.City, segment.AtLeast, segment.Number(3))), []string{"[0] invalid_operator"}},
		{"unknown operator", and(or(valid, cond(segment.OrderCount, "between", segment.Number(3)))), []string{"[0 1] invalid_operator"}},
	})
}

// Test 11.
func TestNewReportsEveryViolation(t *testing.T) {
	root := and(
		or(valid, cond("gender", segment.Yes, nil)),
		valid,
		or(cond(segment.City, segment.Yes, nil)),
	)
	want := []string{"[0 1] unknown_field", "[2 0] invalid_operator"}
	if got := violations(t, root); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Test 6.
func TestNewRejectsValuesOfTheWrongKind(t *testing.T) {
	day := calendar.Date{Year: 2026, Month: time.January, Day: 1}
	bad := []segment.Condition{
		cond(segment.City, segment.In, segment.Number(34)),
		cond(segment.City, segment.In, nil),
		cond(segment.CartAdded, segment.InLastDays, segment.Cities{"İzmir"}),
		cond(segment.Purchased, segment.NotInLastDays, nil),
		cond(segment.OrderCount, segment.Equal, day),
		cond(segment.TotalSpent, segment.AtLeast, nil),
		cond(segment.Registered, segment.OnOrAfter, segment.Number(30)),
		cond(segment.Registered, segment.InLastDays, day),
		cond(segment.PurchasedAfterLastCart, segment.Yes, segment.Number(1)),
		cond(segment.PurchasedAfterLastCart, segment.No, segment.Cities{}),
	}
	for _, c := range bad {
		got := violations(t, and(valid, c))
		if want := []string{"[1] invalid_value"}; !slices.Equal(got, want) {
			t.Errorf("%s %s %#v: got %q, want %q", c.Field, c.Operator, c.Value, got, want)
		}
	}
}

// Test 7.
func TestNewRejectsBadCityLists(t *testing.T) {
	for name, cities := range map[string]segment.Cities{
		"empty":          {},
		"nil":            nil,
		"not a province": {"İzmir", "Londra"},
		"other spelling": {"istanbul"},
		"repeated":       {"İzmir", "Ankara", "İzmir"},
	} {
		for _, op := range []segment.Operator{segment.In, segment.NotIn} {
			got := violations(t, and(cond(segment.City, op, cities)))
			if want := []string{"[0] invalid_value"}; !slices.Equal(got, want) {
				t.Errorf("%s %s: got %q, want %q", op, name, got, want)
			}
		}
	}
	if _, err := segment.New(and(cond(segment.City, segment.In, segment.Cities(person.Provinces)))); err != nil {
		t.Errorf("all 81 provinces: %v", err)
	}
}

// Test 8.
func TestNewEnforcesNumberLimits(t *testing.T) {
	check := func(name string, c segment.Condition, ok bool) {
		t.Helper()
		var want []string
		if !ok {
			want = []string{"[0] invalid_value"}
		}
		if got := violations(t, and(c)); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	for n, ok := range map[int]bool{-1: false, 0: false, 1: true, 3650: true, 3651: false} {
		for _, f := range []segment.Field{segment.CartAdded, segment.Purchased, segment.Registered} {
			check(fmt.Sprintf("%s %d days", f, n), cond(f, segment.InLastDays, segment.Number(n)), ok)
			check(fmt.Sprintf("%s not %d days", f, n), cond(f, segment.NotInLastDays, segment.Number(n)), ok)
		}
		for _, f := range []segment.Field{segment.OrderCount, segment.TotalSpent} {
			check(fmt.Sprintf("%s period %d", f, n), period(f, segment.AtLeast, segment.Number(1), n), ok)
		}
	}
	for f, limit := range map[segment.Field]segment.Number{
		segment.OrderCount: 1_000_000,
		segment.TotalSpent: 10_000_000_000,
	} {
		for n, ok := range map[segment.Number]bool{-1: false, 0: true, limit: true, limit + 1: false} {
			check(fmt.Sprintf("%s %d", f, n), cond(f, segment.Equal, n), ok)
		}
	}
}

// Test 9.
func TestNewAcceptsOnlyRealDatesInRange(t *testing.T) {
	for _, c := range []struct {
		day calendar.Date
		ok  bool
	}{
		{calendar.Date{Year: 2026, Month: time.February, Day: 30}, false},
		{calendar.Date{Year: 2028, Month: time.February, Day: 29}, true},
		{calendar.Date{Year: 2026, Month: 13, Day: 1}, false},
		{calendar.Date{}, false},
		{calendar.Date{Year: 1999, Month: time.December, Day: 31}, false},
		{calendar.Date{Year: 2000, Month: time.January, Day: 1}, true},
		{calendar.Date{Year: 2100, Month: time.December, Day: 31}, true},
		{calendar.Date{Year: 2101, Month: time.January, Day: 1}, false},
	} {
		for _, op := range []segment.Operator{segment.OnOrAfter, segment.OnOrBefore} {
			var want []string
			if !c.ok {
				want = []string{"[0] invalid_value"}
			}
			if got := violations(t, and(cond(segment.Registered, op, c.day))); !slices.Equal(got, want) {
				t.Errorf("%s %v: got %q, want %q", op, c.day, got, want)
			}
		}
	}
}

// Test 10.
func TestNewRejectsPeriodOnFieldsWithoutOne(t *testing.T) {
	for _, c := range []segment.Condition{
		period(segment.City, segment.In, segment.Cities{"İzmir"}, 30),
		period(segment.CartAdded, segment.InLastDays, segment.Number(30), 30),
		period(segment.Purchased, segment.InLastDays, segment.Number(30), 30),
		period(segment.PurchasedAfterLastCart, segment.Yes, nil, 30),
		period(segment.Registered, segment.InLastDays, segment.Number(30), 30),
	} {
		got := violations(t, and(valid, c))
		if want := []string{"[1] unexpected_period"}; !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", c.Field, got, want)
		}
	}
}

// Test 2: conditions do not count as a level.
func TestNewLimitsNesting(t *testing.T) {
	if _, err := segment.New(and(valid, or(valid, and(valid)))); err != nil {
		t.Errorf("three groups: %v", err)
	}
	// Nothing below the fourth level is looked at.
	checkInvalid(t, []invalidCase{
		{"four groups", and(or(and(or(valid)))), []string{"[0 0 0] too_deep"}},
		{"five groups", and(valid, or(and(or(and())))), []string{"[1 0 0] too_deep"}},
	})
}

// Test 3.
func TestNewLimitsConditions(t *testing.T) {
	// n conditions spread over two groups.
	rule := func(n int) segment.Group {
		var first, second []segment.Node
		for i := range n {
			if i < 12 {
				first = append(first, valid)
			} else {
				second = append(second, valid)
			}
		}
		return and(or(first...), or(second...))
	}
	if _, err := segment.New(rule(20)); err != nil {
		t.Errorf("20 conditions: %v", err)
	}
	// The violation points at the first condition over the limit, once.
	checkInvalid(t, []invalidCase{
		{"21 conditions", rule(21), []string{"[1 8] too_many_conditions"}},
		{"25 conditions", rule(25), []string{"[1 8] too_many_conditions"}},
	})
}
