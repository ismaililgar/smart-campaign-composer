package provider

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// judgement is what the limit said about a request.
type judgement struct {
	id     int64     // of its row in requests
	at     time.Time // by the clock of the database
	passed bool
}

// judge records a request for a channel and says whether it passes the limit.
// The two statements travel together and are one transaction: the server does
// not wait for the provider while the channel is locked. The time is read after
// the lock, so the recorded times of a channel are in the order of judging.
func (p *provider) judge(ctx context.Context, m Message) (judgement, error) {
	var j judgement
	batch := &pgx.Batch{}
	batch.Queue("SELECT FROM channels WHERE name = $1 FOR UPDATE", m.Channel)
	// It passes unless the 100th request before it passed less than 1 s ago.
	batch.Queue(`
		INSERT INTO requests (at, channel, key, passed, outcome)
		SELECT t, $1, $2, passed, CASE WHEN passed THEN 'received' ELSE 'over_limit' END
		FROM (SELECT t, coalesce((
				SELECT at FROM requests WHERE channel = $1 AND passed ORDER BY at DESC OFFSET 99 LIMIT 1
			) <= t - interval '1 second', true) AS passed
			FROM (SELECT clock_timestamp() AS t) AS now) AS judged
		RETURNING id, at, passed`, m.Channel, m.Key).
		QueryRow(func(row pgx.Row) error { return row.Scan(&j.id, &j.at, &j.passed) })
	// Close reads the results and reports the commit.
	err := p.pool.SendBatch(ctx, batch).Close()
	return j, err
}

// recordOutcome writes what became of a request that stored nothing.
func (p *provider) recordOutcome(ctx context.Context, j judgement, outcome Outcome) error {
	_, err := p.pool.Exec(ctx, "UPDATE requests SET outcome = $1 WHERE id = $2", string(outcome), j.id)
	return err
}

// recordInvalid records a request that is no message. It does not count for the
// limit. An unusable channel or key is left out.
func (p *provider) recordInvalid(ctx context.Context, m Message) error {
	var channel, key *string
	if knownChannel(m.Channel) {
		channel = &m.Channel
	}
	if usableKey(m.Key) {
		key = &m.Key
	}
	_, err := p.pool.Exec(ctx, `INSERT INTO requests (at, channel, key, passed, outcome)
		VALUES (clock_timestamp(), $1, $2, false, 'invalid')`, channel, key)
	return err
}
