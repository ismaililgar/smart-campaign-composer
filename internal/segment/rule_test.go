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
