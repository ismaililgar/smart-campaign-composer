package db_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// put brings a campaign into a state, with its attempt running or over.
func put(t *testing.T, owner *pgxpool.Pool, id int64, state db.State, over bool) {
	t.Helper()
	ends := "now() + interval '1 hour'"
	if over {
		ends = "now() - interval '1 second'"
	}
	_, err := owner.Exec(context.Background(), `UPDATE campaigns SET state = $2, attempt_ends_at = `+ends+`,
		message = 'old', rule = CASE WHEN $2 = 'ready' THEN '{"version":1,"everyone":true}'::jsonb END
		WHERE id = $1`, id, state)
	if err != nil {
		t.Fatal(err)
	}
}

// row is everything of a campaign that an attempt changes.
func row(t *testing.T, owner *pgxpool.Pool, id int64) string {
	t.Helper()
	var s string
	err := owner.QueryRow(context.Background(),
		"SELECT ROW(state, rule, message, attempt, attempt_ends_at)::text FROM campaigns WHERE id = $1", id).Scan(&s)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Test 27: every state.
func TestWhichCampaignsMayBeTriedAgain(t *testing.T) {
	ctx := context.Background()
	owner, store := campaigns(t)
	for _, c := range []struct {
		state   db.State
		over    bool
		allowed bool
	}{
		{db.Preparing, false, false},
		{db.Preparing, true, true},
		{db.Ready, false, false},
		{db.Ready, true, false},
		{db.Question, false, true},
		{db.Unsupported, false, true},
		{db.NotRecognized, false, true},
		{db.Failed, false, true},
	} {
		id := create(t, store, "a brief").ID
		put(t, owner, id, c.state, c.over)
		before := row(t, owner, id)
		claimed, err := store.ClaimAttempt(ctx, id)
		if !c.allowed {
			if !errors.Is(err, db.ErrNotRetryable) || row(t, owner, id) != before {
				t.Errorf("%s over %v: %v, want it refused and unchanged", c.state, c.over, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s over %v: %v", c.state, c.over, err)
			continue
		}
		if claimed.ID != id || claimed.Brief != "a brief" || claimed.Attempt != 2 || claimed.State != db.Preparing ||
			claimed.Message != "" || claimed.Interrupted {
			t.Errorf("%s: claimed %+v", c.state, claimed)
		}
		var seconds float64
		err = owner.QueryRow(ctx,
			"SELECT extract(epoch FROM attempt_ends_at - now()) FROM campaigns WHERE id = $1", id).Scan(&seconds)
		if err != nil || seconds <= 60 || seconds > 70 {
			t.Errorf("%s: the attempt ends in %v s, %v; want 70 s", c.state, seconds, err)
		}
	}
	if _, err := store.ClaimAttempt(ctx, 999); !errors.Is(err, db.ErrNoCampaign) {
		t.Errorf("an unknown campaign: %v", err)
	}
}

// Test 27.
func TestOneOfManyClaimsWins(t *testing.T) {
	ctx := context.Background()
	owner, store := campaigns(t)
	id := create(t, store, "a brief").ID
	put(t, owner, id, db.Failed, false)

	errs := make(chan error, 20)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			<-start
			_, err := store.ClaimAttempt(ctx, id)
			errs <- err
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	won := 0
	for err := range errs {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, db.ErrNotRetryable):
			t.Error(err)
		}
	}
	if won != 1 {
		t.Errorf("%d claims won, want 1", won)
	}
}

// Test 27: an attempt that is ended early.
func TestAnEndedAttemptCanBeTriedAgainAtOnce(t *testing.T) {
	ctx := context.Background()
	_, store := campaigns(t)
	id := create(t, store, "a brief").ID

	if err := store.EndAttempt(ctx, id, 2); err != nil {
		t.Fatal(err)
	}
	if c, err := store.Campaign(ctx, id); err != nil || c.Interrupted {
		t.Errorf("another attempt ended this one: %+v, %v", c, err)
	}
	if err := store.EndAttempt(ctx, id, 1); err != nil {
		t.Fatal(err)
	}
	if c, err := store.Campaign(ctx, id); err != nil || !c.Interrupted || c.State != db.Preparing {
		t.Errorf("got %+v, %v; want interrupted", c, err)
	}
	if _, err := store.ClaimAttempt(ctx, id); err != nil {
		t.Error(err)
	}
}

// Test 28.
func TestAResultOfAnAttemptThatIsOverIsRefused(t *testing.T) {
	ctx := context.Background()
	owner, store := campaigns(t)
	result := db.Outcome{State: db.Ready, Rule: segment.Everyone()}
	refused := func(name string, id int64, attempt int) {
		t.Helper()
		before := row(t, owner, id)
		err := store.FinishAttempt(ctx, id, attempt, result)
		if !errors.Is(err, db.ErrAttemptOver) || row(t, owner, id) != before {
			t.Errorf("%s: %v, %s -> %s; want it refused and unchanged", name, err, before, row(t, owner, id))
		}
	}

	late := create(t, store, "late").ID
	put(t, owner, late, db.Preparing, true)
	refused("after the end", late, 1)

	earlier := create(t, store, "earlier").ID
	put(t, owner, earlier, db.Failed, false)
	if _, err := store.ClaimAttempt(ctx, earlier); err != nil {
		t.Fatal(err)
	}
	refused("from an earlier attempt", earlier, 1)

	if err := store.FinishAttempt(ctx, earlier, 2, result); err != nil {
		t.Fatalf("the running attempt: %v", err)
	}
	refused("a second result", earlier, 2)
}
