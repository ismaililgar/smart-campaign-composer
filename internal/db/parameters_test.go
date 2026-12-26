package db_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

type recorder struct {
	sql  []string
	args [][]any
}

func (r *recorder) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	r.sql = append(r.sql, data.SQL)
	r.args = append(r.args, data.Args)
	return ctx
}

func (r *recorder) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// everyField returns a rule over all fields. Only its values depend on the
// arguments.
func everyField(t *testing.T, cityNames segment.Cities, days, amount int, day calendar.Date) segment.Rule {
	t.Helper()
	n, money := segment.Number(days), segment.Number(amount)
	return allOf(t,
		cond(segment.City, segment.In, cityNames),
		cond(segment.City, segment.NotIn, cityNames),
		cond(segment.CartAdded, segment.InLastDays, n),
		cond(segment.Purchased, segment.NotInLastDays, n),
		cond(segment.PurchasedAfterLastCart, segment.No, nil),
		group(segment.Or,
			inLast(days, segment.OrderCount, segment.AtLeast, amount),
			cond(segment.TotalSpent, segment.Less, money),
		),
		cond(segment.Registered, segment.OnOrAfter, day),
		cond(segment.Registered, segment.InLastDays, n),
	)
}

// Test 36: no value of a rule becomes part of the SQL text.
func TestCountKeepsValuesOutOfTheSQL(t *testing.T) {
	f := newFixture(t)
	record := &recorder{}
	config := f.pool.Config()
	config.ConnConfig.Tracer = record
	traced, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer traced.Close()
	store := db.NewStore(traced)

	for _, rule := range []segment.Rule{
		everyField(t, segment.Cities{"İzmir"}, 3111, 7111, calendar.Date{Year: 2011, Month: 1, Day: 1}),
		everyField(t, segment.Cities{"Ankara", "Van"}, 3222, 7222, calendar.Date{Year: 2022, Month: 2, Day: 2}),
	} {
		if _, err := store.CountRecipients(context.Background(), rule, now); err != nil {
			t.Fatal(err)
		}
	}

	if len(record.sql) != 2 {
		t.Fatalf("ran %d queries, want one per count", len(record.sql))
	}
	if record.sql[0] != record.sql[1] {
		t.Errorf("the SQL depends on the values:\n%s\n%s", record.sql[0], record.sql[1])
	}
	for _, value := range []string{"İzmir", "Ankara", "Van", "3111", "7111", "3222", "7222", "2011", "2022"} {
		for _, sql := range record.sql {
			if strings.Contains(sql, value) {
				t.Errorf("%q is in the SQL:\n%s", value, sql)
			}
		}
	}
	args := fmt.Sprint(record.args[1])
	for _, value := range []string{"Ankara Van", "7222", "2022-02-02"} {
		if !strings.Contains(args, value) {
			t.Errorf("%q is not among the parameters %s", value, args)
		}
	}
}
