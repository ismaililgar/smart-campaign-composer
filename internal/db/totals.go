package db

import "context"

// ChannelTotals is what happened to all messages of a channel, of every campaign
// and worker.
type ChannelTotals struct {
	Channel string
	States  map[MessageState]int // every state, also those of no message
	Queue   int                  // the messages that are not final
	Retries int                  // requests that sent a message again
	Limited int                  // answers 429 of the provider
}

// Totals reads the totals of every channel.
func (s *Store) Totals(ctx context.Context) ([]ChannelTotals, error) { return nil, nil }
