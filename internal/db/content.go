package db

import (
	"context"
	"errors"
	"time"

	"campaign-composer/internal/content"
)

// ContentState is where the texts of a campaign stand.
type ContentState string

const (
	ContentNone        ContentState = "none"
	ContentRunning     ContentState = "running"
	ContentInterrupted ContentState = "interrupted"
	ContentFailed      ContentState = "failed"
	ContentReady       ContentState = "ready"
)

// Receipt is what an approval did.
type Receipt struct {
	ApprovedAt time.Time
	SMS, Email int
}

var (
	ErrNotReady       = errors.New("the segment is not ready")
	ErrOldVersion     = errors.New("the campaign has another version")
	ErrContentRunning = errors.New("the content is being produced")
	ErrNoChannel      = errors.New("no channel is on")
	ErrApproved       = errors.New("the campaign is approved")
)

var errNotImplemented = errors.New("not implemented")

// ClaimContent starts a production of the texts of a campaign.
func (s *Store) ClaimContent(ctx context.Context, id int64, version int) (Campaign, error) {
	return Campaign{}, errNotImplemented
}

// FinishContent stores what a production ended with. With a problem the texts
// stay.
func (s *Store) FinishContent(ctx context.Context, id int64, attempt int, t content.Texts, problem string) error {
	return errNotImplemented
}

// EndContent ends a running production without a result.
func (s *Store) EndContent(ctx context.Context, id int64, attempt int) error {
	return errNotImplemented
}

// SetChannels stores which channels are on.
func (s *Store) SetChannels(ctx context.Context, id int64, version int, on content.Channels) (Campaign, error) {
	return Campaign{}, errNotImplemented
}
