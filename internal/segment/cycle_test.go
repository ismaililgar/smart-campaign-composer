package segment_test

import (
	"slices"
	"testing"

	"campaign-composer/internal/segment"
)

// Test 65: a group that contains itself has no last level. New must reject it at
// the level limit instead of following it without end.
func TestNewRejectsAGroupThatContainsItself(t *testing.T) {
	children := make([]segment.Node, 1)
	group := segment.Group{Connective: segment.And, Children: children}
	children[0] = group

	want := []string{"[0 0 0] too_deep"}
	if got := violations(t, group); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
