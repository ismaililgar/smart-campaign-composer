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

// dated limits a condition to the orders or cart additions of a date range.
func dated(c segment.Condition, r segment.DateRange) segment.Condition {
	c.Dates = &r
	return c
}

// Test 56: a date range as the period of a total.
func TestNewChecksDatePeriods(t *testing.T) {
	november := dates(firstOfNovember, endOfNovember)
	for _, f := range []segment.Field{segment.OrderCount, segment.TotalSpent} {
		total := cond(f, segment.AtLeast, segment.Number(3))
		if got := violations(t, and(dated(total, november))); got != nil {
			t.Errorf("%s in November: %q", f, got)
		}
		checkInvalid(t, []invalidCase{
			{"both periods", and(dated(period(f, segment.AtLeast, segment.Number(3), 30), november)), []string{"[0] conflicting_periods"}},
			{"reversed", and(dated(total, dates(endOfNovember, firstOfNovember))), []string{"[0] invalid_value"}},
			{"no end", and(dated(total, dates(nil, nil))), []string{"[0] invalid_value"}},
		})
	}
	for _, c := range []segment.Condition{
		cond(segment.City, segment.In, segment.Cities{"İzmir"}),
		cond(segment.CartAdded, segment.Ever, nil),
		cond(segment.CartAdded, segment.InDates, november),
		cond(segment.Purchased, segment.InLastDays, segment.Number(30)),
		cond(segment.PurchasedAfterLastCart, segment.Yes, nil),
		cond(segment.Registered, segment.InLastDays, segment.Number(30)),
	} {
		got := violations(t, and(valid, dated(c, november)))
		if want := []string{"[1] unexpected_period"}; !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", c.Field, got, want)
		}
	}
}

// Test 60.
func TestDescribeDateRanges(t *testing.T) {
	november := dates(firstOfNovember, endOfNovember)
	since, until := dates(firstOfNovember, nil), dates(nil, endOfNovember)
	checkSentences(t, []sentenceCase{
		{cond(segment.Purchased, segment.InDates, november), "1 Kasım 2025 - 30 Kasım 2025 arasında alışveriş yaptı"},
		{cond(segment.Purchased, segment.NotInDates, november), "1 Kasım 2025 - 30 Kasım 2025 arasında alışveriş yapmadı"},
		{cond(segment.CartAdded, segment.InDates, since), "1 Kasım 2025 veya sonrasında sepete ürün ekledi"},
		{cond(segment.CartAdded, segment.NotInDates, until), "30 Kasım 2025 veya öncesinde sepete ürün eklemedi"},
	})
}

// Test 60.
func TestDescribeTotalsInADateRange(t *testing.T) {
	three := segment.Number(3)
	checkSentences(t, []sentenceCase{
		{dated(cond(segment.OrderCount, segment.AtLeast, three), dates(firstOfNovember, endOfNovember)), "1 Kasım 2025 - 30 Kasım 2025 arasında sipariş sayısı: en az 3 adet"},
		{dated(cond(segment.TotalSpent, segment.Less, three), dates(firstOfNovember, nil)), "1 Kasım 2025 veya sonrasında harcama: 0,03 TL'den az"},
		{dated(cond(segment.TotalSpent, segment.Equal, three), dates(nil, endOfNovember)), "30 Kasım 2025 veya öncesinde harcama: tam 0,03 TL"},
	})
}
