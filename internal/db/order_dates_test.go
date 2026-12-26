package db_test

import (
	"testing"

	"campaign-composer/internal/segment"
)

// Test 57: a date range limits which orders a total sees.
func TestCountTotalsInDates(t *testing.T) {
	// One order on each side of November and two inside it, at its edges.
	f := newFixture(t, customer{orders: []order{
		{november(1, 0, 0, -1), 900},
		{november(1, 0, 0, 0), 200},
		{november(30, 23, 59, 59), 300},
		{november(31, 0, 0, 0), 800},
	}})
	from, to := novemberDay(1), novemberDay(30)
	for name, c := range map[string]struct {
		r                   segment.DateRange
		count, sum, largest int
	}{
		"November":        {segment.DateRange{From: from, To: to}, 2, 500, 300},
		"since November":  {segment.DateRange{From: from}, 3, 1300, 800},
		"until November":  {segment.DateRange{To: to}, 3, 1400, 900},
		"a day with none": {segment.DateRange{From: novemberDay(15), To: novemberDay(15)}, 0, 0, 0},
	} {
		for field, value := range map[segment.Field]int{
			segment.OrderCount:   c.count,
			segment.TotalSpent:   c.sum,
			segment.LargestOrder: c.largest,
		} {
			condition := segment.Condition{Field: field, Operator: segment.Equal, Value: segment.Number(value), Dates: &c.r}
			if got := f.count(t, allOf(t, condition)).Selected.Total; got != 1 {
				t.Errorf("%s, %s: not %d", name, field, value)
			}
		}
	}
}
