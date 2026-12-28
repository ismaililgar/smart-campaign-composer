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
	"time"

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

// Options is how the provider behaves.
type Options struct{}

const (
	// workLimit is the time the database work of one request may take.
	workLimit = 5 * time.Second
	maxBody   = 64 << 10 // bytes of a request
	maxKey    = 200      // bytes; an index cannot hold a much longer key
)

type provider struct {
	pool *pgxpool.Pool
}

// New returns the HTTP interface of the provider on the database of pool.
func New(pool *pgxpool.Pool, options Options) http.Handler {
	p := &provider{pool: pool}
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
	m, err := read(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := working(r)
	defer cancel()

	// One statement checks the key and records the message, so that two requests
	// with one key cannot both find it free. The update changes nothing: it
	// makes the statement return the row that was there.
	var a answer
	var same bool
	err = p.pool.QueryRow(ctx, `
		INSERT INTO messages (key, channel, address, subject, body, state)
		VALUES ($1, $2, $3, $4, $5, 'accepted')
		ON CONFLICT (key) DO UPDATE SET key = messages.key
		RETURNING state, id, at, (channel, address, subject, body) = ($2, $3, $4, $5)`,
		m.Key, m.Channel, m.Address, m.Subject, m.Body).Scan(&a.State, &a.ID, &a.At, &same)
	switch {
	case err != nil:
		unavailable(w, err)
	case !same:
		writeError(w, http.StatusConflict, "the key belongs to another content")
	default:
		writeJSON(w, http.StatusOK, a)
	}
}

// read returns the message of a request, or why it is unusable.
func read(w http.ResponseWriter, r *http.Request) (Message, error) {
	var m Message
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&m); err != nil {
		return Message{}, errors.New("not a message")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return Message{}, errors.New("more than one message")
	}
	switch {
	case m.Key == "" || len(m.Key) > maxKey:
		return Message{}, errors.New("key is missing or too long")
	case m.Channel != "sms" && m.Channel != "email":
		return Message{}, errors.New("channel must be sms or email")
	case m.Address == "" || m.Body == "":
		return Message{}, errors.New("address and body are required")
	case (m.Subject != "") != (m.Channel == "email"):
		return Message{}, errors.New("an email has a subject and an SMS has none")
	// PostgreSQL cannot store a zero byte: the request would fail for ever.
	case strings.ContainsRune(m.Key+m.Address+m.Subject+m.Body, 0):
		return Message{}, errors.New("a zero byte cannot be sent")
	}
	return m, nil
}

func (p *provider) state(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := working(r)
	defer cancel()
	var a answer
	err := p.pool.QueryRow(ctx, "SELECT state, id, at, reason FROM messages WHERE key = $1",
		r.PathValue("key")).Scan(&a.State, &a.ID, &a.At, &a.Reason)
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
