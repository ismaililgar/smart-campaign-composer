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
	LeaseOver    Verdict = "lease_over"

	Close Verdict = "close" // final without a request
	Ask   Verdict = "ask"   // the provider is told to cancel the key
)

// Decision is what Check finds.
type Decision struct {
	Verdict
	Final             Result        // Close; Ask: if the key turns out cancelled
	SendLeft, AskLeft time.Duration // of the 60 and the 70 minutes
	MayHaveArrived    bool
	Tries, Questions  int // sends and cancels without a result so far
}

const (
	// hourToSend is how long after the first request of a message left others
	// may leave.
	hourToSend = time.Hour
	// askFor is how long after that a cancel is repeated when the provider gives
	// no answer.
	askFor = 70 * time.Minute
)

// neverArrived are the outcomes of attempts that did not bring the message to
// the provider.
const neverArrived = `('rate_limited', 'no_permission', 'not_sent', 'found', 'no_record', 'no_answer')`

// history is what the earlier attempts of a message tell.
type history struct {
	refused bool   // with a 4xx
	refusal string // its reason
}

// cause is why a message is not to be sent any more, and what that makes of it.
// The first that applies counts. The outcome is the one of an attempt that
// sends nothing.
func cause(stopped, permitted bool, h history, sendLeft time.Duration) (Result, bool) {
	switch {
	case stopped:
		return Result{State: "cancelled", Outcome: "not_sent", Reason: "stopped"}, true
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
// whether its campaign is stopped, whether its person permits the channel now
// and what its earlier attempts
// leave of it: the key of a message that may have arrived is cancelled before it
// is closed, and once a cancel may have left the message is not sent again. It
// changes nothing.
func (q *Queue) Check(ctx context.Context, m Leased) (Decision, error) {
	var stopped, permitted bool
	var h history
	var d Decision
	// One statement, so one snapshot of the lease, the stop, the permission and
	// the attempts, which are found by their primary key. A lease further ahead than
	// leaseAhead is one that Take calls due.
	//
	// An earlier attempt may have arrived unless the provider or this check
	// turned it away, it was given back unsent or it was a cancel. The hour
	// begins with the first request that left; of an attempt without a result it
	// is not known whether one did. A time ahead of the clock, which was set back
	// since, counts from the first later attempt that is not.
	err := q.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT FROM campaign_stops s WHERE s.campaign_id = m.campaign_id),
			CASE m.channel WHEN 'sms' THEN `+smsAllowed+` ELSE `+emailAllowed+` END,
			h.may_have_arrived, h.tries, h.questions, h.refused, h.refusal,
			coalesce(h.first_left + $5::interval - t.at, $5::interval),
			coalesce(h.first_left + $6::interval - t.at, $6::interval)
		FROM messages m
		JOIN campaigns c ON c.id = m.campaign_id
		JOIN people p ON p.id = m.person_id
		CROSS JOIN LATERAL (SELECT steady_now() AS at) t
		CROSS JOIN LATERAL (
			SELECT
				coalesce(bool_or(a.outcome IS NULL OR a.outcome NOT IN
					`+neverArrived+`), false) AS may_have_arrived,
				count(*) FILTER (WHERE a.outcome IS NULL OR a.outcome IN ('unknown', 'unavailable')) AS tries,
				count(*) FILTER (WHERE a.outcome = 'no_answer') AS questions,
				count(*) FILTER (WHERE a.outcome = 'refused') > 0 AS refused,
				coalesce(nullif(max(a.reason) FILTER (WHERE a.outcome = 'refused'), ''), 'refused by the provider') AS refusal,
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
		m.ID, m.Attempt, leaseNeeded, leaseAhead, hourToSend, askFor).Scan(&stopped, &permitted,
		&d.MayHaveArrived, &d.Tries, &d.Questions, &h.refused, &h.refusal,
		&d.SendLeft, &d.AskLeft)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Decision{Verdict: LeaseOver}, nil
	case err != nil:
		return Decision{}, fmt.Errorf("check message %d: %w", m.ID, err)
	}
	final, over := cause(stopped, permitted, h, d.SendLeft)
	if !over && d.Questions > 0 {
		// The key may be cancelled, for the permission that was missing then.
		final, over = cause(stopped, false, h, d.SendLeft)
	}
	switch {
	case !over:
		d.Verdict = MaySend
	case !d.MayHaveArrived && !stopped && !permitted:
		d.Verdict = NotPermitted
	case !d.MayHaveArrived:
		d.Verdict, d.Final = Close, final
	default:
		d.Verdict, d.Final = Ask, final
	}
	return d, nil
}
