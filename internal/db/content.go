package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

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

// ClaimContent starts a production of the texts of a campaign. It ends in the
// database 70 s later by the steady clock, like an attempt of the segment.
func (s *Store) ClaimContent(ctx context.Context, id int64, version int) (Campaign, error) {
	// One statement decides, so that of claims at the same time one wins.
	c, err := scanCampaign(s.pool.QueryRow(ctx, `UPDATE campaigns
		SET version = version + 1, content_attempt = content_attempt + 1, content_problem = '',
		    content_ends_at = steady_now() + interval '70 seconds'
		WHERE `+changeable+` RETURNING `+campaignColumns, id, version))
	return s.changed(ctx, c, err, id)
}

// CheckContent is nil if ClaimContent would start a production now, else the
// reason it would give. It changes nothing.
func (s *Store) CheckContent(ctx context.Context, id int64, version int) error {
	var would bool
	c, err := scanCampaign(s.pool.QueryRow(ctx,
		"SELECT "+campaignColumns+", ("+changeable+") FROM campaigns WHERE id = $1", id, version), &would)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNoCampaign
	case err != nil:
		return fmt.Errorf("check campaign %d: %w", id, err)
	case !would:
		return refusal(c)
	}
	return nil
}

// FinishContent stores what a production ended with, unless it is over: its end
// has passed, another one has started or the campaign is approved. With a
// problem the texts stay.
func (s *Store) FinishContent(ctx context.Context, id int64, attempt int, t content.Texts, problem string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE campaigns
		SET version = version + 1, content_ends_at = NULL, content_problem = $3::text,
		    sms_text = CASE WHEN $3::text = '' THEN $4 ELSE sms_text END,
		    email_subject = CASE WHEN $3::text = '' THEN $5 ELSE email_subject END,
		    email_body = CASE WHEN $3::text = '' THEN $6 ELSE email_body END,
		    texts_typed = CASE WHEN $3::text = '' THEN false ELSE texts_typed END,
		    content_by = CASE WHEN $3::text = '' THEN $7 ELSE content_by END
		WHERE id = $1 AND content_attempt = $2 AND content_ends_at > steady_now() AND approved_at IS NULL`,
		id, attempt, problem, t.SMS, t.Subject, t.Body, s.Model)
	if err != nil {
		return fmt.Errorf("finish the content of campaign %d: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrAttemptOver
	}
	return nil
}

// EndContent ends a running production without a result, so that another can be
// started at once.
func (s *Store) EndContent(ctx context.Context, id int64, attempt int) error {
	_, err := s.pool.Exec(ctx, `UPDATE campaigns SET content_ends_at = steady_now()
		WHERE id = $1 AND content_attempt = $2 AND content_ends_at > steady_now() AND approved_at IS NULL`, id, attempt)
	if err != nil {
		return fmt.Errorf("end the content of campaign %d: %w", id, err)
	}
	return nil
}

// SetChannels stores which channels are on.
func (s *Store) SetChannels(ctx context.Context, id int64, version int, on content.Channels) (Campaign, error) {
	if !on.SMS && !on.Email {
		return Campaign{}, ErrNoChannel
	}
	c, err := scanCampaign(s.pool.QueryRow(ctx, `UPDATE campaigns
		SET version = version + 1, sms_on = $3, email_on = $4
		WHERE `+changeable+` RETURNING `+campaignColumns, id, version, on.SMS, on.Email))
	return s.changed(ctx, c, err, id)
}

// SetTexts stores texts typed by hand. A field that is empty was not sent and
// stays; those of a channel that is off are never changed. A save with another
// version that holds what is stored already succeeds and changes nothing: its
// first answer was lost.
func (s *Store) SetTexts(ctx context.Context, id int64, version int, t content.Texts) (Campaign, error) {
	// One statement decides, as for every change.
	c, err := scanCampaign(s.pool.QueryRow(ctx, `UPDATE campaigns
		SET version = version + 1, texts_typed = true, content_problem = '', content_ends_at = NULL,
		    sms_text = CASE WHEN sms_on AND $3::text <> '' THEN $3::text ELSE sms_text END,
		    email_subject = CASE WHEN email_on AND $4::text <> '' THEN $4::text ELSE email_subject END,
		    email_body = CASE WHEN email_on AND $5::text <> '' THEN $5::text ELSE email_body END
		WHERE `+changeable+` RETURNING `+campaignColumns, id, version, t.SMS, t.Subject, t.Body))
	c, err = s.changed(ctx, c, err, id)
	// A text being written is refused as that, so it never passes for a repeat.
	if (errors.Is(err, ErrOldVersion) || errors.Is(err, ErrApproved)) && stands(t, c.Texts) {
		return c, nil
	}
	return c, err
}

// stands reports whether sent has a field and every field it has is stored.
func stands(sent, stored content.Texts) bool {
	same := func(sent, stored string) bool { return sent == "" || sent == stored }
	return sent != content.Texts{} && same(sent.SMS, stored.SMS) && same(sent.Subject, stored.Subject) &&
		same(sent.Body, stored.Body)
}

// changeable selects campaign $1 if the marketer, who saw version $2, may change
// it now.
const changeable = `id = $1 AND version = $2 AND state = 'ready' AND approved_at IS NULL
	AND (content_ends_at IS NULL OR content_ends_at <= steady_now())`

// changed returns what a change of a changeable campaign gave, or why it was
// refused, then with the campaign as it stands.
func (s *Store) changed(ctx context.Context, c Campaign, err error, id int64) (Campaign, error) {
	switch {
	case err == nil:
		return c, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return Campaign{}, fmt.Errorf("change campaign %d: %w", id, err)
	}
	now, err := scanCampaign(s.pool.QueryRow(ctx, "SELECT "+campaignColumns+" FROM campaigns WHERE id = $1", id))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Campaign{}, ErrNoCampaign
	case err != nil:
		return Campaign{}, fmt.Errorf("read campaign %d: %w", id, err)
	}
	return now, refusal(now)
}

// refusal says why c cannot be changed; if nothing else does, the version has.
func refusal(c Campaign) error {
	switch {
	case c.State != Ready:
		return ErrNotReady
	case c.Receipt != nil:
		return ErrApproved
	case c.Content == ContentRunning:
		return ErrContentRunning
	}
	return ErrOldVersion
}
