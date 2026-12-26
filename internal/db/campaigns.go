package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"campaign-composer/internal/segment"
)

// State is where a campaign stands.
type State string

const (
	Preparing     State = "preparing"
	Ready         State = "ready"
	Question      State = "question"
	Unsupported   State = "unsupported"
	NotRecognized State = "not_recognized"
	Failed        State = "failed"
)

// Campaign is a stored campaign.
type Campaign struct {
	ID        int64
	Brief     string
	State     State
	Rule      segment.Rule // of a ready campaign
	Message   string       // the question or the reason
	Attempt   int
	CreatedAt time.Time
	// Interrupted: still preparing although its attempt has ended.
	Interrupted bool
}

// Outcome is what an attempt ends with.
type Outcome struct {
	State   State
	Rule    segment.Rule
	Message string
}

var (
	ErrNoCampaign  = errors.New("no such campaign")
	ErrDamagedRule = errors.New("the stored rule is damaged")
	// ErrNotRetryable: an attempt is running or the campaign is ready.
	ErrNotRetryable = errors.New("no new attempt for this campaign")
	// ErrAttemptOver: the attempt has ended, so its result is not taken.
	ErrAttemptOver = errors.New("the attempt is over")
)

// campaignColumns are read by scanCampaign in this order.
const campaignColumns = `id, brief, state, message, attempt, created_at,
	state = 'preparing' AND attempt_ends_at <= now()`

func scanCampaign(row pgx.Row, more ...any) (Campaign, error) {
	var c Campaign
	columns := []any{&c.ID, &c.Brief, &c.State, &c.Message, &c.Attempt, &c.CreatedAt, &c.Interrupted}
	err := row.Scan(append(columns, more...)...)
	return c, err
}

// CreateCampaign stores a brief and starts its first attempt.
func (s *Store) CreateCampaign(ctx context.Context, brief string) (Campaign, error) {
	c, err := scanCampaign(s.pool.QueryRow(ctx,
		"INSERT INTO campaigns (brief) VALUES ($1) RETURNING "+campaignColumns, brief))
	if err != nil {
		return Campaign{}, fmt.Errorf("create campaign: %w", err)
	}
	return c, nil
}

// Campaign returns the campaign with id. With ErrDamagedRule it returns the
// campaign without a rule.
func (s *Store) Campaign(ctx context.Context, id int64) (Campaign, error) {
	var rule []byte
	c, err := scanCampaign(s.pool.QueryRow(ctx,
		"SELECT "+campaignColumns+", rule FROM campaigns WHERE id = $1", id), &rule)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Campaign{}, ErrNoCampaign
	case err != nil:
		return Campaign{}, fmt.Errorf("read campaign %d: %w", id, err)
	case c.State != Ready:
		return c, nil
	}
	if c.Rule, err = decodeRule(rule); err != nil {
		return c, fmt.Errorf("campaign %d: %w: %v", id, ErrDamagedRule, err)
	}
	return c, nil
}

// Campaigns returns every campaign, the newest first, without rules.
func (s *Store) Campaigns(ctx context.Context) ([]Campaign, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+campaignColumns+" FROM campaigns ORDER BY id DESC")
	if err != nil {
		return nil, fmt.Errorf("list campaigns: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Campaign, error) { return scanCampaign(row) })
	if err != nil {
		return nil, fmt.Errorf("list campaigns: %w", err)
	}
	return list, nil
}

// FinishAttempt stores what an attempt of a campaign ended with.
func (s *Store) FinishAttempt(ctx context.Context, id int64, attempt int, o Outcome) error {
	var rule []byte
	if o.State == Ready {
		var err error
		if rule, err = encodeRule(o.Rule); err != nil {
			return fmt.Errorf("finish campaign %d: %w", id, err)
		}
	}
	_, err := s.pool.Exec(ctx, "UPDATE campaigns SET state = $2, rule = $3, message = $4 WHERE id = $1",
		id, o.State, rule, o.Message)
	if err != nil {
		return fmt.Errorf("finish campaign %d: %w", id, err)
	}
	return nil
}

// ClaimAttempt starts a new attempt of a campaign that may be tried again.
func (s *Store) ClaimAttempt(ctx context.Context, id int64) (Campaign, error) {
	return Campaign{}, errors.New("claiming is not implemented")
}

// EndAttempt ends a running attempt without a result, so that the campaign can
// be tried again at once.
func (s *Store) EndAttempt(ctx context.Context, id int64, attempt int) error {
	return errors.New("ending is not implemented")
}
