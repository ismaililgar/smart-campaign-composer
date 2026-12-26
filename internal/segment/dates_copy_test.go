package segment_test

import (
	"reflect"
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// datedTree builds the same tree with fresh dates on every call.
func datedTree() segment.Group {
	november := func() segment.DateRange {
		return dates(date(2025, time.November, 1), date(2025, time.November, 30))
	}
	return and(
		cond(segment.CartAdded, segment.InDates, november()),
		dated(cond(segment.OrderCount, segment.AtLeast, segment.Number(3)), november()),
	)
}

// scramble changes every date the tree points to.
func scramble(tree segment.Group) {
	other := calendar.Date{Year: 1900, Month: time.January, Day: 1}
	value := tree.Children[0].(segment.Condition).Value.(segment.DateRange)
	*value.From, *value.To = other, other
	period := tree.Children[1].(segment.Condition).Dates
	*period.From, *period.To = other, other
	period.From, period.To = nil, nil
}

// Test 63: changing the tree given to New does not change the dates of a rule.
func TestRuleDoesNotFollowLaterChangesToItsDates(t *testing.T) {
	tree := datedTree()
	rule, err := segment.New(tree)
	if err != nil {
		t.Fatal(err)
	}
	scramble(tree)
	if got, _ := rule.Root(); !reflect.DeepEqual(got, datedTree()) {
		t.Errorf("the rule changed: %+v", got)
	}
}

// Test 63: neither does changing the tree Root returns.
func TestRuleDoesNotFollowChangesToTheDatesOfItsRoot(t *testing.T) {
	rule, err := segment.New(datedTree())
	if err != nil {
		t.Fatal(err)
	}
	root, _ := rule.Root()
	scramble(root)
	if got, _ := rule.Root(); !reflect.DeepEqual(got, datedTree()) {
		t.Errorf("the rule changed: %+v", got)
	}
}
