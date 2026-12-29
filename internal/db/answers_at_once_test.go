package db_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
)

// many is asApp with enough connections for requests at the same time to meet in
// the database.
func many(t *testing.T, owner *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	config := owner.Config()
	config.ConnConfig.RuntimeParams["role"] = "campaign_app"
	config.MaxConns, config.MinConns = 10, 10
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatalf("pool of the app: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// sameMoment calls f n times at the same moment.
func sameMoment(n int, f func(i int) error) []error {
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			errs[i] = f(i)
		})
	}
	close(start)
	wg.Wait()
	return errs
}

// Row 6: of different answers at the same moment exactly one is taken.
func TestOfDifferentAnswersAtOnceOneStartsAnAttempt(t *testing.T) {
	owner, _ := campaigns(t)
	store := db.NewStore(many(t, owner))
	for range 50 {
		id := asking(t, store)
		answers := func(i int) []db.Answer { return []db.Answer{{Option: 1}, {Text: fmt.Sprintf("answer %d", i)}} }
		var started [8]bool
		errs := sameMoment(8, func(i int) error {
			_, s, err := store.AnswerQuestions(context.Background(), id, 1, answers(i))
			started[i] = s
			return err
		})
		winners := []int{}
		for i, err := range errs {
			switch {
			case err == nil && started[i]:
				winners = append(winners, i)
			case !errors.Is(err, db.ErrOtherAnswers) || started[i]:
				t.Fatalf("campaign %d, answer %d: started %v, %v", id, i, started[i], err)
			}
		}
		if len(winners) != 1 {
			t.Fatalf("campaign %d: answers %v started an attempt, want one", id, winners)
		}
		c := read(t, store, id)
		if c.Attempt != 2 {
			t.Fatalf("campaign %d: attempt %d, want 2", id, c.Attempt)
		}
		wantRounds(t, "stored", c.Rounds,
			db.Round{Number: 1, Questions: twoQuestions, Answers: answers(winners[0])})
	}
}

// Row 5: the same answers at the same moment start one attempt, without an error.
func TestTheSameAnswersAtOnceStartOneAttempt(t *testing.T) {
	owner, _ := campaigns(t)
	store := db.NewStore(many(t, owner))
	for range 50 {
		id := asking(t, store)
		var started [8]bool
		errs := sameMoment(8, func(i int) error {
			c, s, err := store.AnswerQuestions(context.Background(), id, 1, twoAnswers)
			started[i] = s
			if err == nil && c.ID != id {
				return fmt.Errorf("campaign %d returned", c.ID)
			}
			return err
		})
		n := 0
		for i, err := range errs {
			if err != nil {
				t.Fatalf("campaign %d: %v", id, err)
			}
			if started[i] {
				n++
			}
		}
		if c := read(t, store, id); n != 1 || c.Attempt != 2 {
			t.Fatalf("campaign %d: %d started, attempt %d; want 1 and 2", id, n, c.Attempt)
		}
	}
}

// Rows 6 and 9: "try again" beside an answer never throws the answer away.
func TestAnAnswerBesideARetryAlwaysWins(t *testing.T) {
	owner, _ := campaigns(t)
	store := db.NewStore(many(t, owner))
	for range 100 {
		id := asking(t, store)
		var started bool
		errs := sameMoment(2, func(i int) (err error) {
			if i == 0 {
				_, started, err = store.AnswerQuestions(context.Background(), id, 1, twoAnswers)
				return err
			}
			_, err = store.ClaimAttempt(context.Background(), id)
			return err
		})
		if errs[0] != nil || !started || !errors.Is(errs[1], db.ErrNotRetryable) {
			t.Fatalf("campaign %d: the answer: started %v, %v; the retry: %v", id, started, errs[0], errs[1])
		}
		if c := read(t, store, id); c.Attempt != 2 {
			t.Fatalf("campaign %d: attempt %d, want 2", id, c.Attempt)
		}
	}
}
