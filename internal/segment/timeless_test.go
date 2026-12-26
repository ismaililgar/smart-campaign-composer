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

// Test 46: ever and never take no value and no period, on the cart only.
func TestNewChecksTimelessCartConditions(t *testing.T) {
	others := []segment.Field{
		segment.City, segment.Purchased, segment.PurchasedAfterLastCart,
		segment.OrderCount, segment.TotalSpent, segment.Registered,
	}
	for _, op := range []segment.Operator{segment.Ever, segment.Never} {
		if _, err := segment.New(and(cond(segment.CartAdded, op, nil))); err != nil {
			t.Errorf("cart_added %s: %v", op, err)
		}
		cases := []invalidCase{
			{"with a value", and(cond(segment.CartAdded, op, segment.Number(45))), []string{"[0] invalid_value"}},
			{"with a period", and(period(segment.CartAdded, op, nil, 45)), []string{"[0] unexpected_period"}},
		}
		for _, f := range others {
			cases = append(cases, invalidCase{string(f) + " " + string(op), and(cond(f, op, nil)), []string{"[0] invalid_operator"}})
		}
		checkInvalid(t, cases)
	}
}

// Test 47.
func TestDescribeTimelessCartConditions(t *testing.T) {
	checkSentences(t, []sentenceCase{
		{cond(segment.CartAdded, segment.Ever, nil), "Daha önce sepete ürün ekledi"},
		{cond(segment.CartAdded, segment.Never, nil), "Sepete hiç ürün eklemedi"},
	})
}
