package db

// The places of the requests that wait. Slot holds one. A request that got no
// answer may still be in the network and arrive later, so its place is not freed
// by time alone: the caller of Late has heard from the provider again.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	// places is how many requests of a channel, of all workers, wait at once.
	places = 10
	// lostAfter is how long a place is held before it is lost: longer than its
	// request can wait for an answer.
	lostAfter = RequestTime + time.Second
	// lostAhead is the furthest the end of a hold can be from the steady clock.
	// Further ahead comes from a clock that was set back.
	lostAhead = lostAfter + 500*time.Millisecond
	// lateFor is how long after a lost place was freed its request may arrive.
	lateFor = 60 * time.Second
)

// Free gives the place of s back. It does nothing if another holds it by now.
func (q *Queue) Free(ctx context.Context, channel string, s Slot) error {
	_, err := q.pool.Exec(ctx, `UPDATE send_places SET held_until = '-infinity'
		WHERE channel = $1 AND place = $2 AND token = $3`, channel, s.Place, s.Token)
	if err != nil {
		return fmt.Errorf("free %s place %d: %w", channel, s.Place, err)
	}
	return nil
}

// Lost lists the places of channel held for longer than a request can wait. Of
// each only Place and Token are set.
func (q *Queue) Lost(ctx context.Context, channel string) ([]Slot, error) {
	rows, err := q.pool.Query(ctx, `SELECT place, token FROM send_places
		WHERE channel = $1 AND held_until > '-infinity'
			AND (held_until <= steady_now() OR held_until > steady_now() + $2::interval)`,
		channel, lostAhead)
	if err != nil {
		return nil, fmt.Errorf("lost %s places: %w", channel, err)
	}
	lost, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (s Slot, err error) {
		err = row.Scan(&s.Place, &s.Token)
		return s, err
	})
	if err != nil {
		return nil, fmt.Errorf("lost %s places: %w", channel, err)
	}
	return lost, nil
}

// Late frees the lost place of s and counts it as late: what was sent from it
// may still arrive, so the slots are further apart for a while. It does nothing
// if the place was given back or another holds it by now.
func (q *Queue) Late(ctx context.Context, channel string, s Slot) error {
	_, err := q.pool.Exec(ctx, `UPDATE send_places
		SET held_until = '-infinity', late_until = steady_now() + $4::interval
		WHERE channel = $1 AND place = $2 AND token = $3 AND held_until > '-infinity'`,
		channel, s.Place, s.Token, lateFor)
	if err != nil {
		return fmt.Errorf("late %s place %d: %w", channel, s.Place, err)
	}
	return nil
}

// Arrived is a stub.
func (q *Queue) Arrived(ctx context.Context, channel string, message int64, own Slot) error {
	return nil
}
