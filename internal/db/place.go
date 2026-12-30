package db

// The places of the requests that wait. Slot holds one. A request that got no
// answer may still be in the network and arrive later, so its place is not freed
// by time alone: the caller of Late has heard from the provider again. Then the
// request counts as late until it is known to have arrived (Arrived), and else
// for lateFor and as long as request_counts says, also once the place is given
// again. A place whose message still_out names is given last.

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
	// lateFor is how long a place made late counts at least and is not given
	// again.
	lateFor = 60 * time.Second
)

// Free gives the place of s back. It does nothing if another holds it by now.
func (q *Queue) Free(ctx context.Context, channel string, s Slot) error {
	_, err := q.pool.Exec(ctx, `UPDATE send_places SET held_until = '-infinity', message_id = NULL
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
// may still arrive, so the slots are further apart. It does nothing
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

// Arrived is told that the provider has an earlier request of message: the one
// that got its answer from the place of own is not meant. Of the earlier
// requests whose fate is not known one has arrived, so one place of the message
// is freed, the one that would stop counting first. It is freed only if each of
// those requests has a place: else the one that arrived may be one without, and
// all that have one may still be on their way. It frees nothing unless attempt
// is the current one of the message: after it own is not the latest request, and
// the provider may have meant a later one than all that are counted.
func (q *Queue) Arrived(ctx context.Context, channel string, message int64, attempt int, own Slot) error {
	// The places of the message that are not held are late: Free forgets the
	// message. The request of the current attempt is own. The lock on the message
	// keeps Take from beginning another attempt until the place is freed; after a
	// Take that was first, the lock reads the new attempt.
	_, err := q.pool.Exec(ctx, `
		WITH current AS MATERIALIZED (
			SELECT FROM messages WHERE id = $2 AND attempt = $5 FOR SHARE
		), earlier AS NOT MATERIALIZED (
			SELECT place, held_until, late_until FROM send_places
			WHERE channel = $1 AND message_id = $2 AND (place, token) <> ($3, $4)
				AND (held_until > '-infinity' OR late_until > '-infinity')
		), one AS (
			-- The same rows, locked: only the one chosen.
			SELECT place FROM send_places
			WHERE channel = $1 AND message_id = $2 AND (place, token) <> ($3, $4)
				AND (held_until > '-infinity' OR late_until > '-infinity')
				AND EXISTS (SELECT FROM current)
				AND (SELECT count(*) FROM earlier) >= (
					SELECT count(*) FROM attempts a JOIN messages m ON m.id = a.message_id
					WHERE a.message_id = $2 AND a.number < m.attempt
						AND (a.outcome IS NULL OR a.outcome IN ('unknown', 'unavailable', 'no_answer')))
			-- A held place is not late yet: it would count the longest.
			ORDER BY held_until > '-infinity', greatest(held_until, late_until)
			LIMIT 1 FOR UPDATE
		)
		UPDATE send_places p SET held_until = '-infinity', late_until = '-infinity', message_id = NULL
		FROM one WHERE p.channel = $1 AND p.place = one.place`,
		channel, message, own.Place, own.Token, attempt)
	if err != nil {
		return fmt.Errorf("arrived %s message %d: %w", channel, message, err)
	}
	return nil
}
