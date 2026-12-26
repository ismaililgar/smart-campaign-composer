package db

import (
	"context"
	"errors"
	"time"

	"campaign-composer/internal/segment"
)

// ChannelCounts is a number of people per channel.
type ChannelCounts struct {
	SMS   int
	Email int
	Total int // distinct people with a permission for at least one channel
}

// RecipientCounts says how many people a segment rule reaches.
type RecipientCounts struct {
	Selected  ChannelCounts // people matching the rule
	Reachable ChannelCounts // all people
	Everyone  bool          // the rule targets everyone who can be reached
}

// CountRecipients counts the people rule selects at the instant now. Only
// people who permit a channel are counted for it.
func (s *Store) CountRecipients(ctx context.Context, rule segment.Rule, now time.Time) (RecipientCounts, error) {
	return RecipientCounts{}, errors.New("not implemented")
}
