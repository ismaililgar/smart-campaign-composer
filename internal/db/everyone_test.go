package db_test

import (
	"testing"

	"campaign-composer/internal/db"
	"campaign-composer/internal/person"
	"campaign-composer/internal/segment"
)

// Test 40: what counts is who is selected, not how the rule is written.
func TestCountMarksRulesThatSelectEveryone(t *testing.T) {
	f := newFixture(t, customer{city: "Van"}, customer{orders: []order{{daysAgo(3, 12, 0, 0), 100}}})
	month := segment.Number(30)
	for name, rule := range map[string]segment.Rule{
		"no condition":      segment.Everyone(),
		"at least 0 orders": allOf(t, cond(segment.OrderCount, segment.AtLeast, segment.Number(0))),
		"all 81 provinces":  allOf(t, cond(segment.City, segment.In, segment.Cities(person.Provinces))),
		"bought or did not": allOf(t, group(segment.Or,
			cond(segment.Purchased, segment.InLastDays, month),
			cond(segment.Purchased, segment.NotInLastDays, month),
		)),
	} {
		if !f.count(t, rule).Everyone {
			t.Errorf("%s: not marked as everyone", name)
		}
	}
}

// Test 41: reachable people are those who permit a channel, whatever the rule.
func TestCountComparesWithTheReachablePeople(t *testing.T) {
	f := newFixture(t,
		customer{city: "Van"},
		customer{noSMS: true},
		customer{city: "Ankara", noSMS: true, noEmail: true},
	)
	reachable := db.ChannelCounts{SMS: 1, Email: 2, Total: 2}
	for name, c := range map[string]struct {
		rule     segment.Rule
		everyone bool
	}{
		"all but one reachable":       {allOf(t, cities("Van")), false},
		"all but the unreachable one": {allOf(t, cities("Van", "İzmir")), true},
	} {
		got := f.count(t, c.rule)
		if got.Everyone != c.everyone || got.Reachable != reachable {
			t.Errorf("%s: everyone %v, reachable %+v; want %v, %+v", name, got.Everyone, got.Reachable, c.everyone, reachable)
		}
	}
}

// Test 42: with nobody to reach, only the rule without conditions is everyone.
func TestCountWithNobodyReachable(t *testing.T) {
	f := newFixture(t, customer{noSMS: true, noEmail: true})
	if f.count(t, allOf(t, cities("İzmir"))).Everyone {
		t.Error("a condition that selects nobody is marked as everyone")
	}
	if !f.count(t, segment.Everyone()).Everyone {
		t.Error("Everyone() is not marked as everyone")
	}
}
