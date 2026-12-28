// Package provider is the mock of the service that sends SMS and email. It
// keeps one record for each idempotency key.
package provider

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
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
	maxBody   = 64 << 10 // bytes of a request
	maxKey    = 200      // bytes; an index cannot hold a much longer key
)

type provider struct {
	pool *pgxpool.Pool
	// refusals counts the 429 answers of each channel, to alternate the two
	// forms of Retry-After.
	refusals map[string]*atomic.Uint64
}

// New returns the HTTP interface of the provider on the database of pool.
func New(pool *pgxpool.Pool, options Options) http.Handler {
	p := &provider{pool: pool, refusals: map[string]*atomic.Uint64{"sms": {}, "email": {}}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /messages", p.send)
	mux.HandleFunc("GET /messages/{key}", p.state)
	return mux
}

// working returns the context of the database work of r. A request that arrived
// is handled to the end, also if the client has gone.
func working(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(r.Context()), workLimit)
}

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
	j, err := p.judge(ctx, m)
	if err != nil {
		unavailable(w, err)
		return
	}
	if !j.passed {
		p.tooMany(w, m.Channel, j.at)
		return
	}

	// One statement checks the key and records the message, so that two requests
	// with one key cannot both find it free. The update changes nothing: it
	// makes the statement return the row that was there.
	var a answer
	var same bool
	// The outcome of the request is written by the same statement.
	err = p.pool.QueryRow(ctx, `
		WITH stored AS (
			INSERT INTO messages (key, channel, address, subject, body, state)
			VALUES ($1, $2, $3, $4, $5, 'accepted')
			ON CONFLICT (key) DO UPDATE SET key = messages.key
			RETURNING state, id, at, (channel, address, subject, body) = ($2, $3, $4, $5) AS same
		), recorded AS (
			UPDATE requests SET outcome = CASE WHEN stored.same THEN stored.state ELSE 'conflict' END
			FROM stored WHERE requests.id = $6
		)
		SELECT state, id, at, same FROM stored`,
		m.Key, m.Channel, m.Address, m.Subject, m.Body, j.id).Scan(&a.State, &a.ID, &a.At, &same)
	switch {
	case err != nil:
		unavailable(w, err)
	case !same:
		writeError(w, http.StatusConflict, "the key belongs to another content")
	default:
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

// usableKey says whether a key can be stored and asked for.
func usableKey(key string) bool {
	return key != "" && len(key) <= maxKey && utf8.ValidString(key) && !strings.ContainsRune(key, 0)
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
	}
	return m, nil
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
	var a answer
	err := p.pool.QueryRow(ctx, `
		WITH found AS (
			SELECT state, id, at, reason, channel FROM messages WHERE key = $1
		), recorded AS (
			INSERT INTO requests (at, channel, key, passed, outcome)
			SELECT clock_timestamp(), (SELECT channel FROM found), $1, false,
				CASE WHEN EXISTS (SELECT FROM found) THEN 'found' ELSE 'not_found' END
		)
		SELECT state, id, at, reason FROM found`, key).Scan(&a.State, &a.ID, &a.At, &a.Reason)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "no record of the key")
	case err != nil:
		unavailable(w, err)
	default:
		writeJSON(w, http.StatusOK, a)
	}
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
