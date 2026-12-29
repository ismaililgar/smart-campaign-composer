package db

import "context"

// Stop stops the sending of a campaign for good.
func (s *Store) Stop(ctx context.Context, campaign int64) (Progress, error) {
	return Progress{}, nil
}
