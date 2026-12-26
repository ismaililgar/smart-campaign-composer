package db_test

import (
	"testing"

	"campaign-composer/internal/segment"
)

func group(connective segment.Connective, children ...segment.Node) segment.Group {
	return segment.Group{Connective: connective, Children: children}
}

func cities(names ...string) segment.Condition {
	return cond(segment.City, segment.In, segment.Cities(names))
}

// Test 33: A and (B or C) is not (A and B) or C.
func TestCountFollowsTheNesting(t *testing.T) {
	// The person lives in Van (C) and has neither added to a cart (A) nor
	// ordered (B).
	f := newFixture(t, customer{city: "Van"})
	a := cond(segment.CartAdded, segment.InLastDays, segment.Number(30))
	b := cond(segment.Purchased, segment.InLastDays, segment.Number(30))
	c := cities("Van")

	if got := f.count(t, allOf(t, a, group(segment.Or, b, c))).Selected.Total; got != 0 {
		t.Errorf("A and (B or C): %d, want 0", got)
	}
	rule, err := segment.New(group(segment.Or, group(segment.And, a, b), c))
	if err != nil {
		t.Fatal(err)
	}
	if got := f.count(t, rule).Selected.Total; got != 1 {
		t.Errorf("(A and B) or C: %d, want 1", got)
	}
}
