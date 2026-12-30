package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// slotSetBack is how far ahead a row can be before it comes from a clock that
// was set back, and is pulled to that far ahead.
const slotSetBack = time.Second

// Slot is the time a worker was given, or not, to send one message of a channel.
type Slot struct {
	Given bool
	Wait  time.Duration // until the slot, or until it is worth asking again
	Read  time.Time     // just before the clocks were read
	Place int           // of the request among those of the channel that wait
	Token int64         // proves that the place is still this holder's
	// The channel waits after a 429: no slot, and what is held of it goes back.
	Blocked bool
}

// Slot asks for the next time of channel and a place among the requests that
// wait. A time is given at most SlotAhead before it, and only with a free place:
// without one the time does not move on. The place remembers message, whose
// request it is for, and the earlier ones it had whose requests still count.
// After an error no slot is given, though the row may have moved on: that time
// goes unused, and a place held with it is lost.
func (q *Queue) Slot(ctx context.Context, channel string, message int64) (Slot, error) {
	// A connection released inside a transaction is closed by the pool, not reused.
	conn, err := q.pool.Acquire(ctx)
	if err != nil {
		return Slot{}, fmt.Errorf("slot of %s: %w", channel, err)
	}
	defer conn.Release()

	// Two round trips: the clock has to be read after the lock, and Read lies
	// between them, so that waiting for the lock does not count as being late.
	lock := &pgx.Batch{}
	lock.Queue("BEGIN")
	// A slot lost in a crash of the database server lies in the past by the time
	// the server is back.
	lock.Queue("SET LOCAL synchronous_commit = off")
	lock.Queue("SELECT FROM send_slots WHERE channel = $1 FOR UPDATE", channel)
	if err := conn.SendBatch(ctx, lock).Close(); err != nil {
		return Slot{}, fmt.Errorf("slot of %s: %w", channel, err)
	}

	s := Slot{Read: time.Now()}
	take := &pgx.Batch{}
	// Each clock is read once: at, of the database, spaces the slots; steady
	// measures holds, late places and the wait of the channel. A row no more than
	// SlotAhead ahead is given; a time that has passed is not handed out. The
	// places are read after the lock of the row of the channel, so no other taker
	// holds the one chosen here. Free, Late and Arrived lock one place and nothing
	// else: no deadlock.
	//
	// A place that is not held counts as late while it is late for less than
	// lateFor (fresh) or its request counts (request_counts of migration 019), and
	// so does each id in forgotten that counts. A fresh place is not given. One of
	// a message whose request may still be out (still_out: open, uncertain, or
	// cancelled at the provider) is given after the others, and only while no
	// place is held or fresh. A place given keeps in forgotten the ids that
	// count, the one it had with them.
	take.Queue(`
		WITH seen AS MATERIALIZED (
			SELECT channel, next_at, blocked_at, blocked_until, clock_timestamp() AS at,
				steady_now() AS steady
			FROM send_slots WHERE channel = $1
		), used AS MATERIALIZED (
			SELECT count(*) FILTER (WHERE p.held_until > '-infinity') AS waiting,
				count(*) FILTER (WHERE p.held_until = '-infinity' AND (p.late_until > seen.steady
					OR request_counts(p.message_id, seen.steady)))
				+ coalesce(sum((SELECT count(*) FROM unnest(p.forgotten) AS f (id)
					WHERE request_counts(f.id, seen.steady))) FILTER (WHERE p.forgotten <> '{}'), 0) AS late,
				count(*) FILTER (WHERE p.late_until > seen.steady) AS fresh
			FROM send_places p, seen WHERE p.channel = $1
		), free AS (
			SELECT p.place FROM send_places p, seen, used
			WHERE p.channel = $1 AND p.held_until = '-infinity' AND p.late_until <= seen.steady
				AND used.waiting < $5 AND seen.next_at <= seen.at + $2::interval
				AND (seen.blocked_until > seen.steady) IS NOT TRUE
				AND (used.waiting = 0 AND used.fresh = 0
					OR still_out(p.message_id, seen.steady) IS NOT TRUE)
			ORDER BY still_out(p.message_id, seen.steady) IS TRUE,
				p.place
			LIMIT 1
		), held AS (
			UPDATE send_places p SET held_until = seen.steady + $6::interval, token = token + 1,
				message_id = $8,
				forgotten = ARRAY(SELECT f.id FROM unnest(p.forgotten || p.message_id) AS f (id)
					WHERE request_counts(f.id, seen.steady))
			FROM free, seen WHERE p.channel = $1 AND p.place = free.place
			RETURNING p.place, p.token
		)
		UPDATE send_slots s SET next_at = CASE
				WHEN seen.next_at > seen.at + $2::interval THEN least(seen.next_at, seen.at + $4::interval)
				WHEN EXISTS (SELECT FROM held)
					THEN greatest(seen.next_at, seen.at) + $3::interval / greatest($7 - (SELECT late FROM used), 1)
				ELSE seen.next_at
			END
		FROM seen WHERE s.channel = seen.channel
		RETURNING EXISTS (SELECT FROM held),
			least(greatest(seen.next_at - seen.at, '0'), $4::interval),
			coalesce((SELECT place FROM held), 0), coalesce((SELECT token FROM held), 0),
			coalesce(seen.blocked_until > seen.steady, false), coalesce(seen.blocked_at > seen.steady, false)`,
		channel, SlotAhead, slotWindow, slotSetBack, places, lostAfter, slotShare, message)
	take.Queue("COMMIT")
	results := conn.SendBatch(ctx, take)
	var setBack bool
	err = results.QueryRow().Scan(&s.Given, &s.Wait, &s.Place, &s.Token, &s.Blocked, &setBack)
	// Close reads the answer of the commit: without it no slot is given.
	if closeErr := results.Close(); err == nil {
		err = closeErr
	}
	// Apart, and only then: the columns of the wait are not written otherwise.
	if err == nil && setBack {
		err = block(ctx, conn, channel, 0)
	}
	if err != nil {
		return Slot{}, fmt.Errorf("slot of %s: %w", channel, err)
	}
	return s, nil
}
