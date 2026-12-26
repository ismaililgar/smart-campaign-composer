package db_test

import (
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
