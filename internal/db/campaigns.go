package db

import (
	"context"
	"errors"
	"time"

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
)

var errStub = errors.New("campaigns are not implemented")

// CreateCampaign stores a brief and starts its first attempt.
func (s *Store) CreateCampaign(ctx context.Context, brief string) (Campaign, error) {
	return Campaign{}, errStub
}

// Campaign returns the campaign with id.
func (s *Store) Campaign(ctx context.Context, id int64) (Campaign, error) {
	return Campaign{}, errStub
}

// Campaigns returns every campaign, the newest first, without rules.
func (s *Store) Campaigns(ctx context.Context) ([]Campaign, error) {
	return nil, errStub
}

// FinishAttempt stores what an attempt of a campaign ended with.
func (s *Store) FinishAttempt(ctx context.Context, id int64, attempt int, o Outcome) error {
	return errStub
}
