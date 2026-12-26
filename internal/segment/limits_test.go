package segment_test

import (
	"fmt"
	"slices"
	"testing"

	"campaign-composer/internal/segment"
)

// checkLimits checks that f takes 0 to limit, and periods like other totals.
func checkLimits(t *testing.T, f segment.Field, limit segment.Number) {
	t.Helper()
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
	for n, ok := range map[segment.Number]bool{-1: false, 0: true, limit: true, limit + 1: false} {
		check(fmt.Sprintf("%s %d", f, n), cond(f, segment.Equal, n), ok)
	}
	for days, ok := range map[int]bool{0: false, 1: true, 3650: true, 3651: false} {
		check(fmt.Sprintf("%s period %d", f, days), period(f, segment.AtLeast, segment.Number(1), days), ok)
	}
	inNovember := dated(cond(f, segment.AtLeast, segment.Number(1)), dates(firstOfNovember, endOfNovember))
	check(string(f)+" in November", inNovember, true)
}

// Test 58: the largest order has the limits of the total spending.
func TestNewLimitsTheLargestOrder(t *testing.T) {
	checkLimits(t, segment.LargestOrder, 10_000_000_000)
}

// Test 59: the cart count has the limits of the order count.
func TestNewLimitsTheCartCount(t *testing.T) {
	checkLimits(t, segment.CartCount, 1_000_000)
}
