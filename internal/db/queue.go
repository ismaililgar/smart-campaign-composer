package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// LeaseTime is how long a worker holds a message it took.
	LeaseTime = 60 * time.Second
	// RequestTime is how long a worker waits for the answer of the provider.
	RequestTime = 10 * time.Second

	// SlotAhead is how far ahead a slot is given at most, and SlotLate how long
	// after its time it is still good.
	SlotAhead = 25 * time.Millisecond
	SlotLate  = 25 * time.Millisecond

	// The time between two slots of a channel is slotWindow divided by
	// slotShare less the late places: 12.06 ms without late ones. At most 95
	// requests then arrive in a second: the 10 that waited and the 85 of the
	// slots begun within slotWindow. The 5 to spare are for requests the network
	// kept and passes on together.
	slotWindow = time.Second + SlotLate
	slotShare  = 100 - places - 5

	// leaseAhead is the furthest the end of a lease can be from the steady
	// clock. Further ahead comes from a clock that was set back, and the
	// message is due. The margin over LeaseTime is for a clock set back by a
	// little just after a take: without it that take would be free at once.
	leaseAhead = LeaseTime + 500*time.Millisecond

	// MaxWait is the longest wait between two tries of a message, and waitAhead
	// for a waiting message what leaseAhead is for a leased one.
	MaxWait   = 5 * time.Minute
	waitAhead = MaxWait + 500*time.Millisecond
)

// MessageState is where a message stands.
type MessageState string

// Leased is a message one worker holds, with what it sends.
type Leased struct {
	ID                                   int64
	Attempt                              int
	Key, Channel, Address, Subject, Body string
}

// Result is what an attempt ends with.
type Result struct {
	State           MessageState  // "": not final
	Outcome, Reason string        // of the attempt; a final message keeps the reason too
	SentAgo         time.Duration // since the request left; 0: nothing was sent
	Wait            time.Duration // not final: until the next try; 0: due at once
	Arrived         bool          // the provider has an earlier request of the message; not written
}

// Queue hands out the messages.
type Queue struct{ pool *pgxpool.Pool }

// NewQueue returns a Queue using pool, which logs in as the worker.
func NewQueue(pool *pgxpool.Pool) *Queue { return &Queue{pool} }

// Take leases up to limit due messages of channel, the oldest first, and records
// an attempt for each. It is one statement: both happen or neither.
func (q *Queue) Take(ctx context.Context, channel string, limit int) ([]Leased, error) {
	// The comparison with leaseAhead needs a steady_now() of its own for the row:
	// the one in seen is from the start of this statement, and a lease another
	// taker committed after it would look too far ahead, so that the message is
	// taken twice. The first comparison with seen.at only keeps the second call
	// from the rows that cannot be that far ahead.
	//
	// While the channel waits, only what a stop can close without a request is
	// taken. A stop leaves no message queued.
	rows, err := q.pool.Query(ctx, `
		WITH seen AS MATERIALIZED (
			-- A wait that began ahead of the clock is left to Slot, which starts
			-- it again.
			SELECT t.at, EXISTS (SELECT FROM send_slots s WHERE s.channel = $1
				AND s.blocked_until > t.at AND s.blocked_at <= t.at) AS blocked
			FROM (SELECT steady_now() AS at) t
		), due AS (
			SELECT id FROM messages m
			WHERE channel = $1 AND state IN ('queued', 'sending')
				AND (next_at IS NULL OR next_at <= (SELECT at FROM seen)
					OR next_at > (SELECT at FROM seen) + $4::interval AND NOT waiting
						AND next_at > steady_now() + $4::interval
					OR next_at > (SELECT at FROM seen) + $5::interval AND next_at > steady_now() + $5::interval
					-- After a send that failed for the moment there is no next one
					-- if the campaign is stopped. Read here, because the result
					-- and the stop can commit at once and neither sees the other.
					-- The waits after a cancel stay.
					OR waiting
						AND EXISTS (SELECT FROM campaign_stops s WHERE s.campaign_id = m.campaign_id)
						AND EXISTS (SELECT FROM attempts a WHERE a.message_id = m.id AND a.number = m.attempt
							AND a.outcome IN ('unknown', 'unavailable')))
				AND EXISTS (SELECT FROM campaigns c WHERE c.id = m.campaign_id AND c.approved_at IS NOT NULL)
				AND (NOT (SELECT blocked FROM seen) OR state = 'sending'
					AND EXISTS (SELECT FROM campaign_stops s WHERE s.campaign_id = m.campaign_id)
					AND NOT EXISTS (SELECT FROM attempts a WHERE a.message_id = m.id
						AND (a.outcome IS NULL OR a.outcome NOT IN `+neverArrived+`)))
			ORDER BY id LIMIT $2
			FOR UPDATE SKIP LOCKED
		), taken AS (
			UPDATE messages m SET state = 'sending', attempt = attempt + 1, waiting = false,
				next_at = steady_now() + $3::interval
			FROM due WHERE m.id = due.id
			RETURNING m.*
		), recorded AS (
			INSERT INTO attempts (message_id, number, leased_at)
			SELECT id, attempt, next_at - $3::interval FROM taken
		)
		SELECT t.id, t.attempt, c.send_key || ':' || t.person_id || ':' || t.channel,
			t.channel, t.address, t.subject, t.body
		FROM taken t JOIN campaigns c ON c.id = t.campaign_id
		ORDER BY t.id`, channel, limit, LeaseTime, leaseAhead, waitAhead)
	if err != nil {
		return nil, fmt.Errorf("take %s messages: %w", channel, err)
	}
	// An error of the commit arrives after the rows: then none of them is held.
	taken, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Leased])
	if err != nil {
		return nil, fmt.Errorf("take %s messages: %w", channel, err)
	}
	return taken, nil
}

// Finish writes the result of an attempt to the message and its record. It
// writes nothing, and says so, if the lease of m is over or taken by another, or
// the attempt has its result already.
func (q *Queue) Finish(ctx context.Context, m Leased, r Result) (written bool, err error) {
	var sentAgo *time.Duration // NULL: no time of sending
	if r.SentAgo != 0 {
		sentAgo = &r.SentAgo
	}
	// The lock on the open attempt comes first: of two results at once, the
	// second then finds it closed, also when neither is final.
	tag, err := q.pool.Exec(ctx, `
		WITH open AS (
			SELECT message_id, number FROM attempts
			WHERE message_id = $1 AND number = $2 AND ended_at IS NULL
			FOR UPDATE
		), held AS (
			UPDATE messages m SET state = coalesce(nullif($3, ''), state),
				reason = CASE WHEN $3 = '' THEN m.reason ELSE $5 END,
				waiting = $7::interval > '0',
				next_at = CASE WHEN $3 = '' THEN steady_now() + $7::interval ELSE m.next_at END
			FROM open
			WHERE m.id = open.message_id AND m.attempt = open.number
				AND m.state = 'sending' AND m.next_at > steady_now()
			RETURNING m.id, m.attempt
		)
		UPDATE attempts a SET sent_at = steady_now() - $6::interval, ended_at = clock_timestamp(),
			outcome = $4, reason = $5
		FROM held WHERE a.message_id = held.id AND a.number = held.attempt`,
		m.ID, m.Attempt, string(r.State), r.Outcome, r.Reason, sentAgo, r.Wait)
	if err != nil {
		return false, fmt.Errorf("finish message %d: %w", m.ID, err)
	}
	return tag.RowsAffected() == 1, nil
}
