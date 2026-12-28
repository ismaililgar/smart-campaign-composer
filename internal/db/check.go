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

	Close    Verdict = "close"     // final without a request
	Ask      Verdict = "ask"       // the provider is asked now
	AskLater Verdict = "ask_later" // it is asked after a wait
)

// Decision is what Check finds.
type Decision struct {
	Verdict
	Final             Result        // Close, and Ask when "no record" is certain
	Wait              time.Duration // AskLater
	CertainIn         time.Duration // until "no record" counts
	SendLeft, AskLeft time.Duration // of the 60 and the 70 minutes
	MayHaveArrived    bool
	Tries, Questions  int // so far without a result
}

// Check reads, right before a request, whether m is still the caller's to send
// and whether its person permits the channel now. It changes nothing.
func (q *Queue) Check(ctx context.Context, m Leased) (Decision, error) {
	var permitted, mayHaveArrived bool
	var tries int
	// One statement, so one snapshot of the lease, the permission and the
	// attempts. A lease further ahead than leaseAhead is one that Take calls
	// due. An earlier attempt may have arrived unless the provider or this check
	// turned it away, or it was given back unsent.
	err := q.pool.QueryRow(ctx, `
		SELECT CASE m.channel WHEN 'sms' THEN `+smsAllowed+` ELSE `+emailAllowed+` END,
			EXISTS (SELECT FROM attempts a
				WHERE a.message_id = m.id AND a.number < m.attempt
					AND (a.outcome IS NULL OR a.outcome NOT IN ('rate_limited', 'no_permission', 'not_sent'))),
			(SELECT count(*) FROM attempts b
				WHERE b.message_id = m.id AND b.number < m.attempt
					AND (b.outcome IS NULL OR b.outcome IN ('unknown', 'unavailable')))
		FROM messages m
		JOIN campaigns c ON c.id = m.campaign_id
		JOIN people p ON p.id = m.person_id
		WHERE m.id = $1 AND m.attempt = $2 AND m.state = 'sending'
			AND c.approved_at IS NOT NULL
			AND m.next_at >= clock_timestamp() + $3::interval
			AND m.next_at <= clock_timestamp() + $4::interval`,
		m.ID, m.Attempt, leaseNeeded, leaseAhead).Scan(&permitted, &mayHaveArrived, &tries)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Decision{Verdict: LeaseOver}, nil
	case err != nil:
		return Decision{}, fmt.Errorf("check message %d: %w", m.ID, err)
	case permitted:
		return Decision{Verdict: MaySend, Tries: tries}, nil
	case mayHaveArrived:
		return Decision{Verdict: Unsure}, nil
	}
	return Decision{Verdict: NotPermitted}, nil
}
