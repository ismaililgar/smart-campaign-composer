package db_test

import (
	"testing"

	"campaign-composer/internal/segment"
)

// Test 58: one order of the threshold is not the same as orders adding up to it.
func TestCountLargestOrder(t *testing.T) {
	const threshold = 100_000 // cents
	at := daysAgo(100, 12, 0, 0)
	f := newFixture(t, customer{orders: []order{{at, 60_000}, {at, 50_000}}})
	for field, want := range map[segment.Field]int{segment.TotalSpent: 1, segment.LargestOrder: 0} {
		got := f.count(t, allOf(t, cond(field, segment.AtLeast, segment.Number(threshold)))).Selected.Total
		if got != want {
			t.Errorf("600 and 500 TL, %s at least 1.000 TL: %d, want %d", field, got, want)
		}
	}
	for i, kurus := range []int64{threshold - 1, threshold, threshold + 1} {
		// A smaller order beside it must not matter.
		f.only(t, customer{orders: []order{{at, 100}, {at, kurus}}})
		for op, want := range operatorCases {
			got := f.count(t, allOf(t, cond(segment.LargestOrder, op, segment.Number(threshold)))).Selected.Total
			if got != want[i] {
				t.Errorf("largest %d cents, %s %d: %d, want %d", kurus, op, threshold, got, want[i])
			}
		}
	}
	f.only(t, customer{})
	for op, want := range map[segment.Operator]int{segment.Equal: 1, segment.Greater: 0} {
		if got := f.count(t, allOf(t, cond(segment.LargestOrder, op, segment.Number(0)))).Selected.Total; got != want {
			t.Errorf("no order, %s 0: %d, want %d", op, got, want)
		}
	}
}
