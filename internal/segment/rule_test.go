package segment_test

import (
	"reflect"
	"testing"

	"campaign-composer/internal/segment"
)

// Test 13.
func TestOnlyTheRuleWithoutConditionsIsEveryone(t *testing.T) {
	if !segment.Everyone().IsEveryone() {
		t.Error("Everyone() is not everyone")
	}
	rule, err := segment.New(and(valid))
	if err != nil {
		t.Fatal(err)
	}
	if rule.IsEveryone() || (segment.Rule{}).IsEveryone() {
		t.Error("a rule with conditions, or no rule, is everyone")
	}
}

// Test 22.
func TestDescribeEveryone(t *testing.T) {
	want := segment.Description{Text: "Herkes"}
	if got := segment.Everyone().Describe(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Test 12.
func TestRuleDoesNotFollowLaterChangesToItsTree(t *testing.T) {
	cities := segment.Cities{"İzmir"}
	days := 30
	inner := or(cond(segment.City, segment.In, cities), segment.Condition{
		Field: segment.OrderCount, Operator: segment.AtLeast, Value: segment.Number(3), LastDays: &days,
	})
	root := and(inner)
	rule, err := segment.New(root)
	if err != nil {
		t.Fatal(err)
	}
	want := rule.Describe()

	cities[0] = "Londra"
	days = 0
	inner.Children[1] = valid
	root.Children[0] = or()

	if got := rule.Describe(); !reflect.DeepEqual(got, want) {
		t.Errorf("the rule changed:\n got  %+v\n want %+v", got, want)
	}
}

// Changing what Root returns must not reach the rule: it was validated as is.
func TestRuleDoesNotFollowChangesToItsRoot(t *testing.T) {
	rule, err := segment.New(and(
		cond(segment.City, segment.In, segment.Cities{"İzmir"}),
		period(segment.OrderCount, segment.AtLeast, segment.Number(3), 30),
		valid,
	))
	if err != nil {
		t.Fatal(err)
	}
	want := rule.Describe()

	root, ok := rule.Root()
	if !ok {
		t.Fatal("the rule has no root")
	}
	root.Children[0].(segment.Condition).Value.(segment.Cities)[0] = "Londra"
	*root.Children[1].(segment.Condition).LastDays = 0
	root.Children[2] = or()

	if got := rule.Describe(); !reflect.DeepEqual(got, want) {
		t.Errorf("the rule changed:\n got  %+v\n want %+v", got, want)
	}
}
