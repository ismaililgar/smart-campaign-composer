package segment_test

import (
	"slices"
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

func date(year int, month time.Month, day int) *calendar.Date {
	return &calendar.Date{Year: year, Month: month, Day: day}
}

var (
	firstOfNovember = date(2025, time.November, 1)
	endOfNovember   = date(2025, time.November, 30)
)

func dates(from, to *calendar.Date) segment.DateRange {
	return segment.DateRange{From: from, To: to}
}

// Test 56.
func TestNewRejectsBadDateRanges(t *testing.T) {
	good := []segment.DateRange{
		dates(firstOfNovember, endOfNovember),
		dates(firstOfNovember, firstOfNovember),
		dates(firstOfNovember, nil),
		dates(nil, endOfNovember),
	}
	bad := []segment.Value{
		dates(endOfNovember, firstOfNovember),
		dates(date(2025, time.November, 2), firstOfNovember),
		dates(nil, nil),
		dates(date(2026, time.February, 30), nil),
		dates(firstOfNovember, date(2026, time.February, 30)),
		dates(date(1999, time.December, 31), nil),
		dates(nil, date(2101, time.January, 1)),
		segment.Number(30),
		*firstOfNovember,
		&segment.DateRange{From: firstOfNovember},
		nil,
	}
	for _, f := range []segment.Field{segment.CartAdded, segment.Purchased} {
		for _, op := range []segment.Operator{segment.InDates, segment.NotInDates} {
			for _, r := range good {
				if got := violations(t, and(cond(f, op, r))); got != nil {
					t.Errorf("%s %s %v: %q", f, op, r, got)
				}
			}
			for _, v := range bad {
				got := violations(t, and(valid, cond(f, op, v)))
				if want := []string{"[1] invalid_value"}; !slices.Equal(got, want) {
					t.Errorf("%s %s %v: got %q, want %q", f, op, v, got, want)
				}
			}
		}
	}
}
