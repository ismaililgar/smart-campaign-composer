package segment_test

import (
	"testing"

	"campaign-composer/internal/segment"
)

// Test 45: a missing number of days does not silently mean all time.
func TestNewRejectsRecentCartConditionsWithoutDays(t *testing.T) {
	checkInvalid(t, []invalidCase{
		{"in last days", and(valid, cond(segment.CartAdded, segment.InLastDays, nil)), []string{"[1] invalid_value"}},
		{"not in last days", and(cond(segment.CartAdded, segment.NotInLastDays, nil)), []string{"[0] invalid_value"}},
	})
}
