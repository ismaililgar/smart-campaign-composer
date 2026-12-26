package db_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// Test 36 for date ranges, the largest order and the cart count.
func TestCountKeepsDatesAndNewTotalsOutOfTheSQL(t *testing.T) {
	f := newFixture(t)
	record := &recorder{}
	config := f.pool.Config()
	config.ConnConfig.Tracer = record
	traced, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer traced.Close()

	for _, v := range []struct{ day, amount int }{{3, 7111}, {17, 7222}} {
		r := segment.DateRange{From: novemberDay(v.day), To: novemberDay(v.day + 1)}
		total := func(field segment.Field) segment.Condition {
			return segment.Condition{Field: field, Operator: segment.AtLeast, Value: segment.Number(v.amount), Dates: &r}
		}
		rule := allOf(t,
			cond(segment.CartAdded, segment.InDates, r),
			cond(segment.Purchased, segment.NotInDates, r),
			total(segment.LargestOrder),
			total(segment.CartCount),
		)
		if _, err := db.NewStore(traced).CountRecipients(context.Background(), rule, now); err != nil {
			t.Fatal(err)
		}
	}

	if len(record.sql) != 2 || record.sql[0] != record.sql[1] {
		t.Fatalf("the SQL depends on the values: %q", record.sql)
	}
	for _, value := range []string{"2025", "7111", "7222"} {
		if strings.Contains(record.sql[0], value) {
			t.Errorf("%q is in the SQL:\n%s", value, record.sql[0])
		}
	}
}
