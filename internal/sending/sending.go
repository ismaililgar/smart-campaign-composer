// Package sending takes the queued messages and gives them to the provider.
package sending

// Stub: nothing is sent yet.

import (
	"context"
	"time"

	"campaign-composer/internal/db"
)

// Options is how a Sender behaves.
type Options struct {
	Timeout time.Duration // of the wait for an answer; 0: db.RequestTime
}

// Sender sends the messages of a queue.
type Sender struct{}

// New returns a Sender of the messages of q to the provider at providerURL.
func New(q *db.Queue, providerURL string, o Options) *Sender { return &Sender{} }

// Run sends until ctx ends.
func (s *Sender) Run(ctx context.Context) {}
