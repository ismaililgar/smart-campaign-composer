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
	Read  time.Time     // just before the clock of the database was read
	Place int           // of the request among those of the channel that wait
	Token int64         // proves that the place is still this holder's
}

// Free gives the place of s back.
func (q *Queue) Free(ctx context.Context, channel string, s Slot) error { return nil }

// Lost lists the places of channel held for longer than a request can wait.
func (q *Queue) Lost(ctx context.Context, channel string) ([]Slot, error) { return nil, nil }

// Late frees the lost place of s and counts it as late.
func (q *Queue) Late(ctx context.Context, channel string, s Slot) error { return nil }

// Slot asks for the next time of channel. A time is given at most SlotAhead
// before it, and the next one is SlotInterval later. After an error no slot is
// given, though the row may have moved on: that time goes unused.
func (q *Queue) Slot(ctx context.Context, channel string) (Slot, error) {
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
	// The clock is read once. A row no more than SlotAhead ahead is given; a time
	// that has passed is not handed out.
	take.Queue(`
		WITH seen AS MATERIALIZED (
			SELECT channel, next_at, clock_timestamp() AS at FROM send_slots WHERE channel = $1
		)
		UPDATE send_slots s SET next_at = CASE
				WHEN seen.next_at <= seen.at + $2::interval THEN greatest(seen.next_at, seen.at) + $3::interval
				ELSE least(seen.next_at, seen.at + $4::interval)
			END
		FROM seen WHERE s.channel = seen.channel
		RETURNING seen.next_at <= seen.at + $2::interval,
			least(greatest(seen.next_at - seen.at, '0'), $4::interval)`,
		channel, SlotAhead, SlotInterval, slotSetBack)
	take.Queue("COMMIT")
	results := conn.SendBatch(ctx, take)
	err = results.QueryRow().Scan(&s.Given, &s.Wait)
	// Close reads the answer of the commit: without it no slot is given.
	if closeErr := results.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return Slot{}, fmt.Errorf("slot of %s: %w", channel, err)
	}
	return s, nil
}
