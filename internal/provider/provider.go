// Package provider is the mock of the service that sends SMS and email. It
// keeps one record for each idempotency key.
package provider

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Message is the body of POST /messages.
type Message struct {
	Key     string `json:"key"`
	Channel string `json:"channel"`
	Address string `json:"address"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// Options is how the provider behaves. The zero value chooses no error.
type Options struct {
	Rates Rates
	Delay time.Duration // of the outcome Delayed
	// Choose replaces the draw by the rates, for tests.
	Choose func(Message) Outcome
}

const (
	// workLimit is the time the database work of one request may take.
	workLimit = 5 * time.Second
	// readyLimit is shorter than the health check of compose waits.
	readyLimit = 2 * time.Second
	maxBody    = 64 << 10 // bytes of a request
	maxKey     = 200      // bytes; an index cannot hold a much longer key
)

type provider struct {
	pool    *pgxpool.Pool
	options Options
	// refusals counts the 429 answers of each channel, to alternate the two
	// forms of Retry-After.
	refusals map[string]*atomic.Uint64
	windows  map[string]*window
	pending  *pending
}

// New returns the HTTP interface of the provider on the database of pool.
func New(pool *pgxpool.Pool, options Options) http.Handler {
	if options.Choose == nil {
		options.Choose = func(Message) Outcome { return options.Rates.Pick(rand.Float64() * 100) }
	}
	p := &provider{pool: pool, options: options,
		refusals: map[string]*atomic.Uint64{"sms": {}, "email": {}},
		windows:  map[string]*window{"sms": newWindow(), "email": newWindow()},
		pending:  newPending(),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", p.ready)
	mux.HandleFunc("POST /messages", p.send)
	mux.HandleFunc("GET /messages/{key}", p.state)
	mux.HandleFunc("POST /messages/{key}/cancel", p.stop)
	return mux
}

// ready says whether the database answers.
func (p *provider) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readyLimit)
	defer cancel()
	if err := p.pool.Ping(ctx); err != nil {
		unavailable(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// working returns the context of the database work of r. A request that arrived
// is handled to the end, also if the client has gone.
func working(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(r.Context()), workLimit)
}

// refusal is the reason of every permanent refusal.
const refusal = "address_rejected"

// cancelled is the state of a key that is never delivered.
const cancelled = "cancelled"

// answer is what is known about a key.
type answer struct {
	State  string     `json:"state"`
	ID     int64      `json:"id,omitempty"`
	At     *time.Time `json:"at,omitempty"`
	Reason string     `json:"reason,omitempty"`
}

func (p *provider) send(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := working(r)
	defer cancel()
	m, unusable := read(w, r)
	if unusable != nil {
		if err := p.recordInvalid(ctx, m); err != nil {
			unavailable(w, err)
			return
		}
		writeError(w, http.StatusBadRequest, unusable.Error())
		return
	}
	decided := p.pending.add(m.Key)
	defer decided() // if the handler panics
	outcome := p.options.Choose(m)
	j, err := p.judge(ctx, m, outcome)
	decided() // before the delay: the state is told during it
	if err != nil {
		unavailable(w, err)
		return
	}
	switch {
	case !j.passed || outcome == RateLimited:
		p.tooMany(w, m.Channel, j.at)
		return
	case outcome == Temporary:
		writeError(w, http.StatusServiceUnavailable, "try again")
		return
	}
	// The message is stored, or its key is cancelled, which is told at once.
	// Nothing is held while the answer waits.
	if outcome == Delayed && j.record.State != cancelled {
		select {
		case <-time.After(p.options.Delay):
		case <-r.Context().Done():
			return // the client has gone
		}
	}
	switch a := j.record; {
	case a.State == cancelled: // whatever the content, and never dropped
		writeJSON(w, http.StatusGone, answer{State: a.State})
	case !j.same:
		writeError(w, http.StatusConflict, "the key belongs to another content")
	case a.State == "refused":
		writeJSON(w, http.StatusUnprocessableEntity, answer{State: a.State, Reason: a.Reason})
	case outcome == Dropped:
		panic(http.ErrAbortHandler) // closes the connection without an answer
	default:
		if j.known {
			w.Header().Set("Idempotent-Replayed", "true")
		}
		writeJSON(w, http.StatusOK, a)
	}
}

// tooMany answers 429 for a request judged at the time at. The channel is free
// at most one second later. Retry-After says so in seconds and as an HTTP date
// in turn; a date has whole seconds, so it is rounded up.
func (p *provider) tooMany(w http.ResponseWriter, channel string, at time.Time) {
	retry := "1"
	if p.refusals[channel].Add(1)%2 == 0 {
		retry = at.Add(2*time.Second - time.Nanosecond).Truncate(time.Second).UTC().Format(http.TimeFormat)
	}
	w.Header().Set("Retry-After", retry)
	writeError(w, http.StatusTooManyRequests, "too many requests")
}

func knownChannel(channel string) bool { return channel == "sms" || channel == "email" }

// readAsSent says whether s is the text the sender wrote. The decoder puts
// utf8.RuneError where it cannot read a byte or half a surrogate pair, so that
// different texts would look the same; bytes that are no UTF-8 count as that
// character too.
func readAsSent(s string) bool { return !strings.ContainsRune(s, utf8.RuneError) }

// usableKey says whether a key can be stored and asked for.
func usableKey(key string) bool {
	return key != "" && len(key) <= maxKey && readAsSent(key) && !strings.ContainsRune(key, 0)
}

// read returns the message of a request, or why it is unusable, with what could
// be read of it.
func read(w http.ResponseWriter, r *http.Request) (Message, error) {
	var m Message
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&m); err != nil {
		return m, errors.New("not a message")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return m, errors.New("more than one message")
	}
	switch {
	case !usableKey(m.Key):
		return m, errors.New("key is missing or unusable")
	case !knownChannel(m.Channel):
		return m, errors.New("channel must be sms or email")
	case m.Address == "" || m.Body == "":
		return m, errors.New("address and body are required")
	case (m.Subject != "") != (m.Channel == "email"):
		return m, errors.New("an email has a subject and an SMS has none")
	// PostgreSQL cannot store a zero byte: the request would fail for ever.
	case strings.ContainsRune(m.Address+m.Subject+m.Body, 0):
		return m, errors.New("a zero byte cannot be sent")
	case !readAsSent(m.Address + m.Subject + m.Body):
		return m, errors.New("the text is not valid Unicode")
	}
	return m, refused(m)
}

// state answers what is known about a key. The question is recorded too.
func (p *provider) state(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := working(r)
	defer cancel()
	key := r.PathValue("key")
	if !usableKey(key) {
		if err := p.recordInvalid(ctx, Message{}); err != nil {
			unavailable(w, err)
			return
		}
		writeError(w, http.StatusNotFound, "no record of the key")
		return
	}
	// No connection is held while waiting: the requests waited for may need it.
	if err := p.pending.wait(ctx, key); err != nil {
		unavailable(w, err)
		return
	}
	a, found, err := p.look(ctx, key)
	switch {
	case err != nil:
		unavailable(w, err)
	case !found:
		writeError(w, http.StatusNotFound, "no record of the key")
	default:
		writeJSON(w, http.StatusOK, a)
	}
}

// stop cancels a key: a message with it that was not delivered before never is.
// The answer says what became of the key.
//
// It does not wait for the requests of the key that are queued in this process:
// whoever takes the key first in the database decides, and the other follows.
func (p *provider) stop(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := working(r)
	defer cancel()
	key := r.PathValue("key")
	if !usableKey(key) {
		if err := p.recordInvalid(ctx, Message{}); err != nil {
			unavailable(w, err)
			return
		}
		writeError(w, http.StatusBadRequest, "key is unusable")
		return
	}
	a, err := p.cancelKey(ctx, key)
	if err != nil {
		unavailable(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// cancelKey records key as cancelled if it has no record, and records the
// request. It returns the record of the key, only once it is committed. The
// update changes nothing: it makes the statement return the row that was there.
// The limit is not touched, so the channel is not locked.
func (p *provider) cancelKey(ctx context.Context, key string) (a answer, err error) {
	batch := &pgx.Batch{}
	batch.Queue("BEGIN")
	holdKey(ctx, batch, key)
	batch.Queue(`
		WITH stored AS (
			INSERT INTO messages (key, channel, address, subject, body, state)
			VALUES ($1, '', '', '', '', 'cancelled')
			ON CONFLICT (key) DO UPDATE SET key = messages.key
			RETURNING state, id, at, reason, channel
		), recorded AS (
			INSERT INTO requests (at, channel, key, passed, outcome)
			SELECT clock_timestamp(), nullif(channel, ''), $1, false,
				CASE state WHEN 'cancelled' THEN 'cancelled' ELSE 'found' END
			FROM stored
		)
		SELECT state, id, at, reason FROM stored`, key).QueryRow(func(row pgx.Row) error {
		return row.Scan(&a.State, &a.ID, &a.At, &a.Reason)
	})
	batch.Queue("COMMIT")
	// Close reads the results and reports the commit. A connection that is left
	// in a transaction is closed, not used again.
	err = p.pool.SendBatch(ctx, batch).Close()
	return a, err
}

// look reads and records what is known about a key, after any request for it
// that is still undecided in the database, of this process or another. It is one
// transaction.
func (p *provider) look(ctx context.Context, key string) (a answer, found bool, err error) {
	batch := &pgx.Batch{}
	holdKey(ctx, batch, key)
	batch.Queue(`
		WITH found AS (
			SELECT state, id, at, reason, channel FROM messages WHERE key = $1
		), recorded AS (
			INSERT INTO requests (at, channel, key, passed, outcome)
			SELECT clock_timestamp(), (SELECT nullif(channel, '') FROM found), $1, false,
				CASE WHEN EXISTS (SELECT FROM found) THEN 'found' ELSE 'not_found' END
		)
		SELECT state, id, at, reason FROM found`, key).QueryRow(func(row pgx.Row) error {
		err := row.Scan(&a.State, &a.ID, &a.At, &a.Reason)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		found = err == nil
		return err
	})
	err = p.pool.SendBatch(ctx, batch).Close()
	return a, found, err
}

func unavailable(w http.ResponseWriter, err error) {
	log.Printf("database: %v", err)
	writeError(w, http.StatusServiceUnavailable, "try again")
}

func writeError(w http.ResponseWriter, status int, reason string) {
	writeJSON(w, status, map[string]string{"error": reason})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The client has gone if this fails; there is nothing left to tell it.
	_ = json.NewEncoder(w).Encode(value)
}
