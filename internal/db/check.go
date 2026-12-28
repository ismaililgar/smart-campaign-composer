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

const (
	// hourToSend is how long after the first request of a message left others
	// may leave.
	hourToSend = time.Hour
	// AskAfter is how long after a request left its message is asked about at
	// the earliest.
	AskAfter = 10 * time.Second
)

// history is what the earlier attempts of a message tell.
type history struct {
	refused bool   // with a 4xx
	refusal string // its reason
}

// cause is why a message is not to be sent any more, and what that makes of it.
// The first that applies counts. The outcome is the one of an attempt that
// sends nothing.
func cause(permitted bool, h history, sendLeft time.Duration) (Result, bool) {
	switch {
	case !permitted:
		return Result{State: "skipped", Outcome: "no_permission", Reason: "no permission"}, true
	case h.refused:
		return Result{State: "failed", Outcome: "not_sent", Reason: h.refusal}, true
	case sendLeft <= 0:
		return Result{State: "failed", Outcome: "not_sent", Reason: "not accepted within an hour"}, true
	}
	return Result{}, false
}

// Check reads, right before a request, whether m is still the caller's to send,
// whether its person permits the channel now and what its earlier attempts
// leave of it. It changes nothing.
func (q *Queue) Check(ctx context.Context, m Leased) (Decision, error) {
	var permitted bool
	var h history
	var d Decision
	// One statement, so one snapshot of the lease, the permission and the
	// attempts, which are found by their primary key. A lease further ahead than
	// leaseAhead is one that Take calls due.
	//
	// An earlier attempt may have arrived unless the provider or this check
	// turned it away, it was given back unsent or it was a question. The hour
	// begins with the first request that left; of an attempt without a result it
	// is not known whether one did. A time ahead of the clock, which was set back
	// since, counts from the first later attempt that is not.
	err := q.pool.QueryRow(ctx, `
		SELECT CASE m.channel WHEN 'sms' THEN `+smsAllowed+` ELSE `+emailAllowed+` END,
			h.may_have_arrived, h.tries, h.questions, h.refused, h.refusal,
			coalesce(h.first_left + $5::interval - t.at, $5::interval)
		FROM messages m
		JOIN campaigns c ON c.id = m.campaign_id
		JOIN people p ON p.id = m.person_id
		CROSS JOIN LATERAL (SELECT clock_timestamp() AS at) t
		CROSS JOIN LATERAL (
			SELECT
				coalesce(bool_or(a.outcome IS NULL OR a.outcome NOT IN
					('rate_limited', 'no_permission', 'not_sent', 'found', 'no_record', 'no_answer')), false) AS may_have_arrived,
				count(*) FILTER (WHERE a.outcome IS NULL OR a.outcome IN ('unknown', 'unavailable')) AS tries,
				count(*) FILTER (WHERE a.outcome = 'no_answer') AS questions,
				count(*) FILTER (WHERE a.outcome = 'refused') > 0 AS refused,
				coalesce(max(a.reason) FILTER (WHERE a.outcome = 'refused'), '') AS refusal,
				min(r.at) FILTER (WHERE a.outcome IS NULL OR a.sent_at IS NOT NULL AND a.outcome NOT IN
					('no_permission', 'not_sent', 'found', 'no_record', 'no_answer')) AS first_left
			FROM attempts a
			CROSS JOIN LATERAL (
				SELECT CASE WHEN coalesce(a.sent_at, a.leased_at) <= t.at THEN coalesce(a.sent_at, a.leased_at)
					ELSE coalesce((SELECT b.leased_at FROM attempts b
						WHERE b.message_id = a.message_id AND b.number > a.number AND b.leased_at <= t.at
						ORDER BY b.number LIMIT 1), t.at)
				END AS at
			) r
			WHERE a.message_id = m.id AND a.number < m.attempt
		) h
		WHERE m.id = $1 AND m.attempt = $2 AND m.state = 'sending'
			AND c.approved_at IS NOT NULL
			AND m.next_at >= t.at + $3::interval
			AND m.next_at <= t.at + $4::interval`,
		m.ID, m.Attempt, leaseNeeded, leaseAhead, hourToSend).Scan(&permitted,
		&d.MayHaveArrived, &d.Tries, &d.Questions, &h.refused, &h.refusal, &d.SendLeft)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Decision{Verdict: LeaseOver}, nil
	case err != nil:
		return Decision{}, fmt.Errorf("check message %d: %w", m.ID, err)
	}
	final, over := cause(permitted, h, d.SendLeft)
	switch {
	case !over:
		d.Verdict = MaySend
	case permitted:
		d.Verdict, d.Final = Close, final
	case d.MayHaveArrived:
		d.Verdict = Unsure
	default:
		d.Verdict = NotPermitted
	}
	return d, nil
}
