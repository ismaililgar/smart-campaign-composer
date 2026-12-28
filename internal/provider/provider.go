// Package provider is the mock of the service that sends SMS and email. It
// keeps one record for each idempotency key.
package provider

import (
	"context"
	"net/http"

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

// Migrate brings the database of the provider up to date.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error { return nil }

// New returns the HTTP interface of the provider on the database of pool.
func New(pool *pgxpool.Pool, options Options) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotImplemented)
	})
}
