package db

import (
	"context"
	"errors"
	"fmt"
)

// Stop stops the sending of a campaign for good and returns where its messages
// then stand. A stopped or completed one stays as it is.
func (s *Store) Stop(ctx context.Context, campaign int64) (Progress, error) {
	c, err := s.approvedCampaign(ctx, campaign)
	if err != nil {
		return Progress{}, err
	}
	// A completed campaign gets no stop: it was not stopped. Of stops at once
	// one is stored, and the others wait for its commit. The trigger of the table
	// does the rest in the same transaction.
	_, err = s.pool.Exec(ctx, `INSERT INTO campaign_stops (campaign_id)
		SELECT $1 WHERE EXISTS (SELECT FROM messages WHERE campaign_id = $1 AND state IN ('queued', 'sending'))
		ON CONFLICT (campaign_id) DO NOTHING`, campaign)
	if err != nil {
		return Progress{}, fmt.Errorf("stop campaign %d: %w", campaign, err)
	}
	// Read after the commit, so never older than the stop.
	if c, err = s.approvedCampaign(ctx, campaign); err != nil {
		return Progress{}, err
	}
	return *c.Progress, nil
}

// approvedCampaign is Campaign for one that is approved. A damaged rule does not
// keep it from being stopped.
func (s *Store) approvedCampaign(ctx context.Context, id int64) (Campaign, error) {
	c, err := s.Campaign(ctx, id)
	switch {
	case err != nil && !errors.Is(err, ErrDamagedRule):
		return Campaign{}, err
	case c.Progress == nil:
		return Campaign{}, ErrNotApproved
	}
	return c, nil
}
