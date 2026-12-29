package db

import (
	"context"
	"fmt"
)

// messageStates is every state a message can be in.
var messageStates = []MessageState{"queued", "sending", "sent", "failed", "skipped", "uncertain", "cancelled"}

// ChannelTotals is what happened to all messages of a channel, of every campaign
// and worker.
type ChannelTotals struct {
	Channel string
	States  map[MessageState]int // every state, also those of no message
	Queue   int                  // the messages that are not final, also the uncertain ones
	Retries int                  // requests that sent a message again
	Limited int                  // answers 429 of the provider
}

// Totals reads the totals of every channel from the messages and the records of
// their attempts, in one statement: they fit together, and no process keeps any.
//
// A retry is a request for a message that had one before. An attempt counts once
// its result is known, or once a later one shows that it will not come: the
// request of a worker that died may have left. Cancels at the provider and
// attempts that sent nothing are no requests, but a 429 to a cancel looks like
// one to a message and counts as a request.
func (s *Store) Totals(ctx context.Context) ([]ChannelTotals, error) {
	rows, err := s.pool.Query(ctx, `
		WITH counted AS (
			SELECT channel, shown AS state, count(*) AS messages,
				count(*) FILTER (WHERE state IN ('queued', 'sending')) AS open
			FROM (SELECT m.channel, m.state, `+shownState+` AS shown FROM messages m OFFSET 0) m
			GROUP BY channel, shown
		), requested AS (
			SELECT m.channel, count(*) - 1 AS retries,
				count(*) FILTER (WHERE a.outcome = 'rate_limited') AS limited
			FROM attempts a JOIN messages m ON m.id = a.message_id
			WHERE a.outcome IN ('accepted', 'refused', 'unknown', 'unavailable', 'rate_limited')
				OR a.outcome IS NULL AND a.number < m.attempt
			GROUP BY m.id
		), requests AS (
			SELECT channel, sum(retries) AS retries, sum(limited) AS limited FROM requested GROUP BY channel
		)
		SELECT c.channel, s.state, coalesce(counted.messages, 0), coalesce(counted.open, 0),
			coalesce(requests.retries, 0)::bigint, coalesce(requests.limited, 0)::bigint
		FROM unnest(ARRAY['sms', 'email']) WITH ORDINALITY AS c(channel, nth)
		CROSS JOIN unnest($1::text[]) WITH ORDINALITY AS s(state, nth)
		LEFT JOIN counted ON counted.channel = c.channel AND counted.state = s.state
		LEFT JOIN requests ON requests.channel = c.channel
		ORDER BY c.nth, s.nth`, messageStates)
	if err != nil {
		return nil, fmt.Errorf("read the totals: %w", err)
	}
	defer rows.Close()
	var totals []ChannelTotals
	for rows.Next() {
		var t ChannelTotals
		var state MessageState
		var messages, open int
		if err := rows.Scan(&t.Channel, &state, &messages, &open, &t.Retries, &t.Limited); err != nil {
			return nil, fmt.Errorf("read the totals: %w", err)
		}
		if len(totals) == 0 || totals[len(totals)-1].Channel != t.Channel {
			t.States = map[MessageState]int{}
			totals = append(totals, t)
		}
		last := &totals[len(totals)-1]
		last.States[state] = messages
		last.Queue += open
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the totals: %w", err)
	}
	return totals, nil
}
