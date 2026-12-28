package provider

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// judgement is what became of a message: what the limit said and, if something
// was stored or found for its key, that record.
type judgement struct {
	at     time.Time // by the clock of the database
	passed bool
	record answer // the record of the key afterwards
	same   bool   // whether that record has the content of the message
}

// judge records a request, says whether it passes the limit and, if it does and
// its outcome stores something, records its message. The outcome is chosen
// before.
//
// It takes two round trips. The first begins the transaction, gives it an end
// and takes the key, so that the state of the key is not told until the request
// is decided. The second locks the channel, judges and commits: the server does
// not wait for the provider while the channel is locked, and the channel stays
// locked until the message is committed. So no request of a channel is judged
// while the message of an earlier one is still waiting to be written, and a
// message cannot be refused a time and yet be stored.
//
// The second statement checks the key and records the message at once, so that
// two requests with one key cannot both find it free. The update changes
// nothing: it makes the statement return the row that was there.
func (p *provider) judge(ctx context.Context, m Message, outcome Outcome) (judgement, error) {
	state, reason := "accepted", ""
	if outcome == Permanent {
		state, reason = "refused", refusal
	}
	stores := outcome != Temporary && outcome != RateLimited
	// What the request is recorded as, unless it is over the limit, meets another
	// content or a refusal.
	answered := string(outcome)
	if outcome == Normal || outcome == Permanent {
		answered = "accepted"
	}

	var j judgement
	w := p.windows[m.Channel]
	if err := w.enter(ctx); err != nil {
		return j, err
	}
	defer w.leave()
	conn, err := p.pool.Acquire(ctx)
	if err != nil {
		return j, err
	}
	// A connection that is still in a transaction is closed, not used again.
	defer conn.Release()
	first := &pgx.Batch{}
	first.Queue("BEGIN")
	holdKey(ctx, first, m.Key)
	if err := conn.SendBatch(ctx, first).Close(); err != nil {
		return j, err
	}
	batch := &pgx.Batch{}
	batch.Queue("SELECT FROM channels WHERE name = $1 FOR UPDATE", m.Channel)
	// A request passes only if the 100th before it passed more than 1 s ago, by
	// the times in the database and by those of the window. The time is read
	// when the statement runs: after the lock of the channel, and with the
	// tables it writes to already open to it.
	batch.Queue(`
		WITH judged AS MATERIALIZED (
			SELECT t, coalesce((
				SELECT at FROM requests WHERE channel = $1 AND passed ORDER BY at DESC OFFSET 99 LIMIT 1
			) < t - interval '1 second', true) AND $10 AS passed
			FROM (SELECT clock_timestamp() AS t) AS now
		), stored AS (
			INSERT INTO messages (key, channel, address, subject, body, state, reason, at)
			SELECT $2, $1, $3, $4, $5, $6, $7, t FROM judged WHERE passed AND $8
			ON CONFLICT (key) DO UPDATE SET key = messages.key
			RETURNING state, id, at, reason, (channel, address, subject, body) = ($1, $3, $4, $5) AS same
		), recorded AS (
			INSERT INTO requests (at, channel, key, passed, outcome)
			SELECT t, $1, $2, passed, CASE
				WHEN NOT passed THEN 'over_limit'
				WHEN NOT same THEN 'conflict'
				WHEN state = 'refused' THEN 'refused'
				ELSE $9 END
			FROM judged LEFT JOIN stored ON true
		)
		SELECT t, passed, coalesce(state, ''), coalesce(id, 0), at, coalesce(reason, ''), coalesce(same, false)
		FROM judged LEFT JOIN stored ON true`,
		m.Channel, m.Key, m.Address, m.Subject, m.Body, state, reason, stores, answered, w.free()).
		QueryRow(func(row pgx.Row) error {
			return row.Scan(&j.at, &j.passed, &j.record.State, &j.record.ID, &j.record.At, &j.record.Reason, &j.same)
		})
	batch.Queue("COMMIT")
	// Close reads the results and reports the commit.
	err = conn.SendBatch(ctx, batch).Close()
	w.done(j.passed, err)
	return j, err
}

// decideBefore is how long before the provider stops waiting the server ends a
// transaction of it.
const decideBefore = 500 * time.Millisecond

// holdKey queues the start of a transaction about key: its end, and a lock of
// the key until then. The server ends the transaction by itself before the
// deadline of ctx, also if the provider cannot reach it, and closes the
// connection. So a write that reaches the database late finds no transaction,
// and a request answered 503 stores nothing afterwards.
func holdKey(ctx context.Context, batch *pgx.Batch, key string) {
	deadline, _ := ctx.Deadline() // that of working
	left := max(time.Until(deadline)-decideBefore, time.Millisecond)
	batch.Queue("SELECT set_config('transaction_timeout', $1, true)", strconv.FormatInt(left.Milliseconds(), 10))
	batch.Queue("SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", key)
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
