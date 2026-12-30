package db

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	beatEvery = 300 * time.Millisecond
	// Longer than a keeper that is alive leaves the row unmoved.
	beatWatch = 1500 * time.Millisecond
	// A connection that went silent is given up, and does not stop the clock.
	beatLimit = 2 * time.Second
)

// The clock is read by a statement of its own, after the lock of the row: a
// value from before a wait for the lock would count time twice.
const lockClock = "SELECT FROM steady_clock FOR UPDATE"

// KeepTime moves the steady clock on until ctx ends. Any number of processes may
// do so at once. A jump of the clock of the database moves it by a second at
// most.
func KeepTime(ctx context.Context, pool *pgxpool.Pool) {
	var logged time.Time // of the trouble that lasts
	report := func(err error) {
		switch {
		case err == nil:
			logged = time.Time{}
		case ctx.Err() == nil && time.Since(logged) >= time.Minute:
			log.Printf("steady clock: %v", err)
			logged = time.Now()
		}
	}

	for started := false; !started; {
		err := catchUp(ctx, pool)
		report(err)
		if started = err == nil; !started && !pauseFor(ctx, beatEvery) {
			return
		}
	}
	for ctx.Err() == nil {
		// At most a second is added: more is a jump, or a time without beats.
		report(move(ctx, pool, `UPDATE steady_clock s SET
			at = coalesce(s.at + greatest(least(c.now - s.seen_at, '1 second'), '0'), c.now),
			seen_at = c.now
			FROM (SELECT clock_timestamp() AS now) c`))
		pauseFor(ctx, beatEvery)
	}
}

// catchUp adds the time in which no process kept the clock, before the first
// beat. A row that nobody moves while it is watched was left alone. Its whole
// age since seen_at is added, not since at: a jump that was swallowed before
// does not come back.
func catchUp(ctx context.Context, pool *pgxpool.Pool) error {
	call, cancel := context.WithTimeout(ctx, beatLimit)
	defer cancel()
	var seen *time.Time
	if err := pool.QueryRow(call, "SELECT seen_at FROM steady_clock").Scan(&seen); err != nil {
		return fmt.Errorf("look: %w", err)
	}
	if seen == nil { // never moved
		return nil
	}
	if !pauseFor(ctx, beatWatch) {
		return ctx.Err()
	}
	// Only if the row is still as it was watched: of two that start together one
	// adds the time, and beside a live keeper none does.
	return move(ctx, pool, `UPDATE steady_clock s SET
		at = s.at + greatest(c.now - s.seen_at, '0'),
		seen_at = c.now
		FROM (SELECT clock_timestamp() AS now) c
		WHERE s.seen_at = $1`, *seen)
}

// move runs one update of the clock under the lock of its row. Both statements
// go out together and are one transaction: the lock is not held while the
// database waits for this process.
func move(ctx context.Context, pool *pgxpool.Pool, update string, args ...any) error {
	call, cancel := context.WithTimeout(ctx, beatLimit)
	defer cancel()
	batch := &pgx.Batch{}
	batch.Queue(lockClock)
	batch.Queue(update, args...)
	if err := pool.SendBatch(call, batch).Close(); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	return nil
}

// TimeMoves returns once the steady clock has been seen to move, or ctx ended.
// Until then, after all processes were away, the clock is behind by that time: a
// lease, a place or a wait written now would end as soon as it is added.
func TimeMoves(ctx context.Context, pool *pgxpool.Pool) {
	var logged time.Time
	var first, seen *time.Time
	for looked := false; ; {
		call, cancel := context.WithTimeout(ctx, beatLimit)
		err := pool.QueryRow(call, "SELECT seen_at FROM steady_clock").Scan(&seen)
		cancel()
		switch {
		case err != nil:
			if ctx.Err() == nil && time.Since(logged) >= time.Minute {
				log.Printf("steady clock: %v", err)
				logged = time.Now()
			}
		case !looked:
			first, looked = seen, true
		case seen != nil && (first == nil || !seen.Equal(*first)):
			return
		}
		if !pauseFor(ctx, beatEvery/3) {
			return
		}
	}
}

// pauseFor waits for d and says whether ctx has not ended.
func pauseFor(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
	return ctx.Err() == nil
}

// KeepTime is KeepTime on the database of the queue.
func (q *Queue) KeepTime(ctx context.Context) { KeepTime(ctx, q.pool) }

// TimeMoves is TimeMoves on the database of the queue.
func (q *Queue) TimeMoves(ctx context.Context) { TimeMoves(ctx, q.pool) }
