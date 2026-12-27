package db

import (
	"context"
	"errors"
	"time"
)

// Preview is what the marketer is about to approve.
type Preview struct {
	RecipientCounts
	List    string         // names the people and channels
	TooLong map[string]int // field to the people for whom it is too long
	Repeats []Repeat
}

// Repeat is an approved campaign with the same brief or the same rule.
type Repeat struct {
	ID                  int64
	ApprovedAt          time.Time
	SameBrief, SameRule bool
}

// Approval is what the marketer saw.
type Approval struct {
	Version int
	List    string
	Repeats []int64
}

// Refusals of an approval.
var (
	ErrNoText      = errors.New("a channel has no text")
	ErrTooLong     = errors.New("a text is too long")
	ErrNobody      = errors.New("nobody would get the campaign")
	ErrListChanged = errors.New("the recipient list has changed")
	ErrRepeat      = errors.New("a repeated campaign is not confirmed")
)

// Preview says what an approval of the campaign would do at the instant now.
func (s *Store) Preview(ctx context.Context, id int64, now time.Time) (Preview, error) {
	return Preview{}, errNotImplemented
}

// Approve approves the campaign and queues its messages.
func (s *Store) Approve(ctx context.Context, id int64, a Approval, now time.Time) (Receipt, error) {
	return Receipt{}, errNotImplemented
}
