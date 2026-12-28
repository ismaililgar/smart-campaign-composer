package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// leaseNeeded is what must be left of a lease before a request: the longest wait
// for the answer and a second to write it.
const leaseNeeded = RequestTime + time.Second

// Verdict is what the check before a request says.
type Verdict string

const (
	MaySend      Verdict = "may_send"
	NotPermitted Verdict = "not_permitted"
	Unsure       Verdict = "unsure" // not permitted now, but an earlier attempt may have arrived
	LeaseOver    Verdict = "lease_over"
)

// Check reads, right before a request, whether m is still the caller's to send
// and whether its person permits the channel now. It changes nothing.
func (q *Queue) Check(ctx context.Context, m Leased) (Verdict, error) {
	var permitted, mayHaveArrived bool
	// One statement, so one snapshot of the lease, the permission and the
	// attempts. A lease further ahead than leaseAhead is one that Take calls
	// due. An earlier attempt may have arrived unless the provider or this check
	// turned it away.
	err := q.pool.QueryRow(ctx, `
		SELECT CASE m.channel WHEN 'sms' THEN `+smsAllowed+` ELSE `+emailAllowed+` END,
			EXISTS (SELECT FROM attempts a
				WHERE a.message_id = m.id AND a.number < m.attempt
					AND (a.outcome IS NULL OR a.outcome NOT IN ('rate_limited', 'no_permission')))
		FROM messages m
		JOIN campaigns c ON c.id = m.campaign_id
		JOIN people p ON p.id = m.person_id
		WHERE m.id = $1 AND m.attempt = $2 AND m.state = 'sending'
			AND c.approved_at IS NOT NULL
			AND m.next_at >= clock_timestamp() + $3::interval
			AND m.next_at <= clock_timestamp() + $4::interval`,
		m.ID, m.Attempt, leaseNeeded, leaseAhead).Scan(&permitted, &mayHaveArrived)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return LeaseOver, nil
	case err != nil:
		return "", fmt.Errorf("check message %d: %w", m.ID, err)
	case permitted:
		return MaySend, nil
	case mayHaveArrived:
		return Unsure, nil
	}
	return NotPermitted, nil
}
