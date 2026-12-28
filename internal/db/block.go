package db

// The wait of a channel after a 429, for all workers. It is in send_slots:
// Slot gives none of it and Take takes nothing of it until blocked_until.

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
)

// LongestWait is the longest wait a channel can be told: what a number too
// large to hold becomes.
const LongestWait = time.Duration(math.MaxInt64) / time.Microsecond * time.Microsecond

// Block makes channel wait: no slot of it is given for that long. A wait that
// ends later stays. One that began ahead of the clock, which was set back since,
// starts again from now, so Block with a wait of 0 does only that.
func (q *Queue) Block(ctx context.Context, channel string, wait time.Duration) error {
	if err := block(ctx, q.pool, channel, wait); err != nil {
		return fmt.Errorf("block %s: %w", channel, err)
	}
	return nil
}

func block(ctx context.Context, on interface {
	SendBatch(context.Context, *pgx.Batch) pgx.BatchResults
}, channel string, wait time.Duration) error {
	// One implicit transaction. The lock comes first, so that the clock is read
	// after any other writer of the row.
	batch := &pgx.Batch{}
	batch.Queue("SELECT FROM send_slots WHERE channel = $1 FOR UPDATE", channel)
	batch.Queue(`
		WITH seen AS MATERIALIZED (SELECT clock_timestamp() AS at)
		UPDATE send_slots s SET blocked_at = seen.at,
			blocked_until = greatest(seen.at + $2::interval, CASE
				WHEN s.blocked_at > seen.at THEN seen.at + (s.blocked_until - s.blocked_at)
				ELSE s.blocked_until END)
		FROM seen WHERE s.channel = $1`, channel, wait)
	return on.SendBatch(ctx, batch).Close()
}
