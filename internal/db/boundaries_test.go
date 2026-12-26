package db_test

import (
	"context"
	"testing"
	"time"

	"campaign-composer/internal/segment"
)

// Test 23: the last 30 days are today and the 30 calendar days before it.
func TestCountLastDaysBoundary(t *testing.T) {
	f := newFixture(t)
	for _, field := range []struct {
		field  segment.Field
		person func(at time.Time) customer
	}{
		{segment.CartAdded, func(at time.Time) customer { return customer{carts: []time.Time{at}} }},
		{segment.Purchased, func(at time.Time) customer { return customer{orders: []order{{at, 100}}} }},
		{segment.Registered, func(at time.Time) customer { return customer{registered: at} }},
	} {
		for _, c := range []struct {
			name string
			at   time.Time
			in   int // 1 if it is within the last 30 days
		}{
			{"today", daysAgo(0, 9, 0, 0), 1},
			{"first instant of the 30th day", daysAgo(30, 0, 0, 0), 1},
			{"a second before it", daysAgo(30, 0, 0, -1), 0},
		} {
			f.only(t, field.person(c.at))
			for op, want := range map[segment.Operator]int{segment.InLastDays: c.in, segment.NotInLastDays: 1 - c.in} {
				got := f.count(t, allOf(t, cond(field.field, op, segment.Number(30)))).Selected.Total
				if got != want {
					t.Errorf("%s %s, %s: %d, want %d", field.field, op, c.name, got, want)
				}
			}
		}
	}
}

// Test 24: at 00:30 in Türkiye it is still the previous day in UTC.
func TestCountDaysFollowTurkishTime(t *testing.T) {
	justAfterMidnight := time.Date(2026, time.March, 14, 21, 30, 0, 0, time.UTC) // 15 March 00:30
	f := newFixture(t,
		customer{orders: []order{{daysAgo(30, 0, 0, 0), 100}}},
		customer{orders: []order{{daysAgo(30, 0, 0, -1), 100}}},
	)
	got, err := f.store.CountRecipients(context.Background(),
		allOf(t, cond(segment.Purchased, segment.InLastDays, segment.Number(30))), justAfterMidnight)
	if err != nil {
		t.Fatal(err)
	}
	if got.Selected.Total != 1 {
		t.Errorf("selected %d, want only the order on the 30th day back in Türkiye", got.Selected.Total)
	}
}
