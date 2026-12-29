package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
)

// columnsOfRounds are the columns of the table of the rounds.
func columnsOfRounds(t *testing.T, owner *pgxpool.Pool) []string {
	t.Helper()
	var column string
	var columns []string
	forEachRow(t, owner, `SELECT column_name::text FROM information_schema.columns
		WHERE table_name = 'clarifications' ORDER BY ordinal_position`,
		[]any{&column}, func() { columns = append(columns, column) })
	if len(columns) == 0 {
		t.Fatal("there is no table clarifications")
	}
	return columns
}

// Row 11: what was asked and answered is final, for the app and for the owner.
func TestQuestionsAndAnswersAreFinal(t *testing.T) {
	ctx := context.Background()
	owner, store := campaigns(t)
	app := asApp(t, owner)

	// One answered round, one open round, and one with everything different to
	// copy from.
	answered := asking(t, store)
	answer(t, store, answered, 1, twoAnswers)
	open := asking(t, store)
	other := create(t, store, "a brief").ID
	ask(t, store, other, 1, []db.Asked{{Text: "?", Options: []string{"a", "b"}}})
	answer(t, store, other, 1, []db.Answer{{Option: 1}})
	ask(t, store, other, 2, nextQuestions)
	answer(t, store, other, 2, []db.Answer{{Text: "something else"}})

	// The rows are found by their campaign column, whatever it is called.
	columns := columnsOfRounds(t, owner)
	var campaignColumn string
	for _, c := range columns {
		if c == "campaign_id" || c == "campaign" {
			campaignColumn = c
		}
	}
	if campaignColumn == "" {
		t.Fatalf("no column of the campaign among %v", columns)
	}
	row := func(id int64) (s string) {
		t.Helper()
		err := owner.QueryRow(ctx, "SELECT coalesce(string_agg(to_jsonb(q)::text, ';'), '') FROM clarifications q WHERE "+
			campaignColumn+" = $1", id).Scan(&s)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	for name, id := range map[string]int64{"answered": answered, "open": open} {
		before := row(id)
		var fromOpen []string // columns an open round has no value for yet
		for _, column := range columns {
			// The value the same column has in another round.
			change := "UPDATE clarifications SET " + column + " = (SELECT " + column + " FROM clarifications o WHERE o." +
				campaignColumn + " = $2 ORDER BY o::text DESC LIMIT 1) WHERE " + campaignColumn + " = $1 AND " +
				column + " IS DISTINCT FROM (SELECT " + column + " FROM clarifications o WHERE o." + campaignColumn +
				" = $2 ORDER BY o::text DESC LIMIT 1)"
			var empty bool
			if err := owner.QueryRow(ctx, "SELECT coalesce("+column+"::text, '[]') = '[]' FROM clarifications WHERE "+campaignColumn+" = $1",
				id).Scan(&empty); err != nil {
				t.Fatal(err)
			}
			if empty {
				fromOpen = append(fromOpen, column)
				continue // the answers are still to be written
			}
			for role, pool := range map[string]*pgxpool.Pool{"the app": app, "the owner": owner} {
				tag, err := pool.Exec(ctx, change, id, other)
				if err == nil && tag.RowsAffected() > 0 {
					t.Errorf("%s round, %s: %s changed %s", name, column, role, column)
				}
			}
			if answeredRound := name == "answered"; answeredRound {
				if _, err := owner.Exec(ctx, "UPDATE clarifications SET "+column+" = NULL WHERE "+campaignColumn+" = $1", id); err == nil {
					t.Errorf("the owner emptied %s of an answered round", column)
				}
			}
		}
		if after := row(id); after != before {
			t.Errorf("%s round changed: %s, was %s", name, after, before)
		}
		if name == "answered" && len(fromOpen) != 0 {
			t.Errorf("an answered round without %v", fromOpen)
		}
	}
	for _, statement := range []string{
		"DELETE FROM clarifications", "TRUNCATE clarifications", "DROP TABLE clarifications",
		"ALTER TABLE clarifications DISABLE TRIGGER ALL",
	} {
		var refused *pgconn.PgError
		if _, err := app.Exec(ctx, statement); !errors.As(err, &refused) || refused.Code != "42501" {
			t.Errorf("%s: %v, want it refused for the app", statement, err)
		}
	}
}

// Row 11: the worker has no right on the rounds.
func TestTheWorkerSeesNoQuestions(t *testing.T) {
	owner, store := campaigns(t)
	asking(t, store)
	worker := asWorker(t, owner)
	for _, statement := range []string{
		"SELECT FROM clarifications",
		"INSERT INTO clarifications DEFAULT VALUES",
		"DELETE FROM clarifications",
	} {
		var refused *pgconn.PgError
		if err := try(t, worker, statement); !errors.As(err, &refused) || refused.Code != "42501" {
			t.Errorf("%s: %v, want it refused for the worker", statement, err)
		}
	}
}
