package db_test

import (
	"context"
	"testing"

	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// Test 34: permission is applied whatever the rule says.
func TestCountAppliesPermissionPerChannel(t *testing.T) {
	f := newFixture(t, customer{}, customer{noSMS: true}, customer{noEmail: true}, customer{noSMS: true, noEmail: true})
	want := db.ChannelCounts{SMS: 2, Email: 2, Total: 3}
	for name, rule := range map[string]segment.Rule{
		"a condition": allOf(t, cond(segment.City, segment.In, segment.Cities{"İzmir"})),
		"everyone":    segment.Everyone(),
	} {
		if got := f.count(t, rule).Selected; got != want {
			t.Errorf("%s: selected %+v, want %+v", name, got, want)
		}
	}
}

// Test 37: the zero Rule is not a rule for everyone.
func TestCountRefusesTheZeroRule(t *testing.T) {
	f := newFixture(t, customer{})
	got, err := f.store.CountRecipients(context.Background(), segment.Rule{}, now)
	if err == nil || got != (db.RecipientCounts{}) {
		t.Errorf("CountRecipients = %+v, %v; want no counts and an error", got, err)
	}
}

// Test 31.
func TestCountByCity(t *testing.T) {
	f := newFixture(t, customer{city: "İzmir"}, customer{city: "Ankara"}, customer{city: "Van"}, customer{city: "Van"})
	cities := segment.Cities{"İzmir", "Ankara"}
	if got := f.count(t, allOf(t, cond(segment.City, segment.In, cities))).Selected.Total; got != 2 {
		t.Errorf("in: %d, want 2", got)
	}
	if got := f.count(t, allOf(t, cond(segment.City, segment.NotIn, segment.Cities{"İzmir"}))).Selected.Total; got != 3 {
		t.Errorf("not in: %d, want 3", got)
	}
}

// With more email than SMS permissions, the two channels cannot be mixed up.
func TestCountKeepsTheChannelsApart(t *testing.T) {
	f := newFixture(t, customer{noEmail: true}, customer{noSMS: true}, customer{noSMS: true})
	want := db.ChannelCounts{SMS: 1, Email: 2, Total: 3}
	for name, rule := range map[string]segment.Rule{
		"a condition": allOf(t, cond(segment.City, segment.In, segment.Cities{"İzmir"})),
		"everyone":    segment.Everyone(),
	} {
		got := f.count(t, rule)
		if got.Selected != want || got.Reachable != want {
			t.Errorf("%s: selected %+v, reachable %+v; want %+v", name, got.Selected, got.Reachable, want)
		}
	}
}
