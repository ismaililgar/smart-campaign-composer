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
	known  bool   // whether the key had a record before this request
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
// nothing: it makes the statement return the row that was there. Whether there
// was one is read by the same statement, which does not see its own insert;
// every writer of the key holds it, so no other commits in between.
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
	var id int64 // of the record of this request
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
	boot, since, err := machineNow()
	if err != nil {
		return j, err
	}
	batch := &pgx.Batch{}
	batch.Queue("SELECT FROM channels WHERE name = $1 FOR UPDATE", m.Channel)
	// The messages passed before are settled: each gets a time of the machine
	// after its commit, as far as this process knows one. A record gets its id
	// under the lock of the channel, which is held until its commit ends. So
	// every record with an id up to that of the last judging of this process
	// was committed, or never will be, when that one was: before lastSince was
	// read. A record that another provider passed later has a higher id and is
	// left, so that no time before its commit is put on it.
	batch.Queue(`UPDATE requests SET settled = $3 WHERE channel = $1 AND passed AND settled IS NULL AND id <= $2`,
		m.Channel, w.lastID, w.lastSince)
	// A request passes only if the 100th before it passed more than 1 s ago, by
	// two clocks that nobody can set:
	//   - that of the window of this process;
	//   - that of the machine: the time at which that message was settled,
	//     against one read before the statement is sent. One that is not settled
	//     counts as committed just now.
	// The machine clock says nothing about a record of another boot, or machine.
	// Only then the clock of the database decides, by the time of the record: it
	// shuts the channel if that lies within the last second. A time ahead does
	// not: the clock was set back since.
	batch.Queue(`
		WITH judged AS MATERIALIZED (
			SELECT t, $10 AND coalesce((
				SELECT CASE WHEN boot = $11 THEN coalesce(settled < $12::bigint - 1000000000, false)
					ELSE at < t - interval '1 second' OR at > t END
				FROM requests WHERE channel = $1 AND passed
				ORDER BY id DESC LIMIT 1 OFFSET 99
			), true) AS passed
			FROM (SELECT clock_timestamp() AS t) AS now
		), stored AS (
			INSERT INTO messages (key, channel, address, subject, body, state, reason, at)
			SELECT $2, $1, $3, $4, $5, $6, $7, t FROM judged WHERE passed AND $8
			ON CONFLICT (key) DO UPDATE SET key = messages.key
			RETURNING state, id, at, reason, (channel, address, subject, body) = ($1, $3, $4, $5) AS same
		), recorded AS (
			INSERT INTO requests (at, channel, key, passed, boot, outcome)
			SELECT t, $1, $2, passed, $11, CASE
				WHEN NOT passed THEN 'over_limit'
				WHEN state = 'cancelled' THEN 'gone'
				WHEN NOT same THEN 'conflict'
				WHEN state = 'refused' THEN 'refused'
				ELSE $9 END
			FROM judged LEFT JOIN stored ON true
			RETURNING id
		)
		SELECT (SELECT id FROM recorded), t, passed, coalesce(state, ''), coalesce(id, 0), at, coalesce(reason, ''), coalesce(same, false),
			EXISTS (SELECT FROM messages WHERE key = $2)
		FROM judged LEFT JOIN stored ON true`,
		m.Channel, m.Key, m.Address, m.Subject, m.Body, state, reason, stores, answered, w.free(), boot, since).
		QueryRow(func(row pgx.Row) error {
			return row.Scan(&id, &j.at, &j.passed, &j.record.State, &j.record.ID, &j.record.At, &j.record.Reason, &j.same, &j.known)
		})
	batch.Queue("COMMIT")
	// Close reads the results and reports the commit.
	err = conn.SendBatch(ctx, batch).Close()
	w.done(j.passed, err)
	if err == nil {
		// Without a reading the pair of an earlier judging stays, which is true
		// as well.
		if _, after, err := machineNow(); err == nil {
			w.lastID, w.lastSince = id, after
		}
	}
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
