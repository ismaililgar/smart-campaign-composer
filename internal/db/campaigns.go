package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"campaign-composer/internal/content"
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
	Message   string       // the reason, or of a failed campaign the kind of the failure
	Attempt   int
	CreatedAt time.Time
	// Interrupted: still preparing although its attempt has ended.
	Interrupted bool

	Version        int
	Channels       content.Channels
	Texts          content.Texts
	Typed          bool // the texts were typed by hand
	Content        ContentState
	ContentProblem string
	ContentAttempt int
	Stated         Stated
	// Rounds are the questions asked so far with their answers. Read by Campaign,
	// AnswerQuestions, ClaimAttempt and ClaimContent.
	Rounds  []Round
	Receipt *Receipt // of an approved campaign
	// Progress is where the messages of an approved campaign stand, read by
	// Campaign only.
	Progress *Progress
	// ByChannel is the same for each channel, with the speed. Read by Campaign only.
	ByChannel *ByChannel
	// SendState is where the sending stands; empty before the approval. Read by
	// Campaign and Campaigns.
	SendState SendState
	// SegmentBy and ContentBy are the LLM that made the stored rule and the stored
	// texts: empty if there are none, or if the texts were typed without one.
	SegmentBy, ContentBy string
}

// SendState is where the sending of an approved campaign stands.
type SendState string

const (
	SendRunning   SendState = "sending"
	SendStopping  SendState = "stopping" // stopped, but not every message is final
	SendStopped   SendState = "stopped"  // with at least one message cancelled
	SendCompleted SendState = "completed"
)

// ByChannel is where the messages of a campaign stand on each channel.
type ByChannel struct{ SMS, Email ChannelProgress }

// ChannelProgress counts the messages of one channel by their state. An open
// message of which an earlier request may have arrived is uncertain, not sending.
type ChannelProgress struct {
	Queued, Sending, Sent, Failed, Skipped, Uncertain, Cancelled int

	PerSecond float64 // accepted by the provider, the mean of the last speedWindow
}

// Progress counts the messages of a campaign by their state.
type Progress struct {
	Queued, Sending, Sent, Failed, Skipped, Uncertain int
	Completed                                         bool // every message is final
	Cancelled                                         int
	Stopped                                           bool
	UncertainOpen                                     int // of Uncertain, those still being tried
}

// Outcome is what an attempt ends with.
type Outcome struct {
	State   State
	Rule    segment.Rule
	Message string
	// Of a Question. After MaxRounds rounds they are not stored and the campaign
	// ends as Rewrite.
	Questions []Asked
	// Of a Ready one: the channels the brief names, nil for both, and what else it
	// says about the texts.
	Channels *content.Channels
	Turkish  bool
	Tone     string
}

var (
	ErrNoCampaign  = errors.New("no such campaign")
	ErrDamagedRule = errors.New("the stored rule is damaged")
	// ErrNotRetryable: an attempt is running or the campaign is ready.
	ErrNotRetryable = errors.New("no new attempt for this campaign")
	// ErrKeyReused: the key of a request belongs to a campaign of another brief.
	ErrKeyReused = errors.New("the key belongs to another brief")
	// ErrNotApproved: only an approved campaign can be stopped.
	ErrNotApproved = errors.New("the campaign is not approved")
	// ErrAttemptOver: the attempt has ended, so its result is not taken.
	ErrAttemptOver = errors.New("the attempt is over")
)

// campaignColumns are read by scanCampaign in this order.
const campaignColumns = `id, brief, state, message, attempt, created_at,
	state = 'preparing' AND attempt_ends_at <= steady_now(),
	version, sms_on, email_on, sms_text, email_subject, email_body, content_attempt, content_problem,
	CASE WHEN content_ends_at > steady_now() THEN 'running'
	     WHEN content_ends_at IS NOT NULL THEN 'interrupted'
	     WHEN content_problem <> '' THEN 'failed'
	     WHEN sms_text <> '' OR email_subject <> '' OR email_body <> '' THEN 'ready'
	     ELSE 'none' END,
	approved_at,
	(SELECT count(*) FROM messages m WHERE m.campaign_id = campaigns.id AND m.channel = 'sms'),
	(SELECT count(*) FROM messages m WHERE m.campaign_id = campaigns.id AND m.channel = 'email'),
	channels_stated, turkish_stated, tone, texts_typed, segment_by, content_by, ` + roundsColumn

func scanCampaign(row pgx.Row, more ...any) (Campaign, error) {
	var c Campaign
	var approved *time.Time
	var sms, email int
	var rounds []byte
	columns := []any{&c.ID, &c.Brief, &c.State, &c.Message, &c.Attempt, &c.CreatedAt, &c.Interrupted,
		&c.Version, &c.Channels.SMS, &c.Channels.Email, &c.Texts.SMS, &c.Texts.Subject, &c.Texts.Body,
		&c.ContentAttempt, &c.ContentProblem, &c.Content, &approved, &sms, &email,
		&c.Stated.Channels, &c.Stated.Turkish, &c.Stated.Tone, &c.Typed, &c.SegmentBy, &c.ContentBy, &rounds}
	err := row.Scan(append(columns, more...)...)
	if approved != nil {
		c.Receipt = &Receipt{ApprovedAt: *approved, SMS: sms, Email: email}
	}
	if err == nil && rounds != nil {
		err = json.Unmarshal(rounds, &c.Rounds)
	}
	return c, err
}

// CreateCampaign stores a brief and starts its first attempt.
func (s *Store) CreateCampaign(ctx context.Context, brief string) (Campaign, error) {
	c, _, err := s.CreateCampaignOnce(ctx, brief, "")
	return c, err
}

// CreateCampaignOnce is CreateCampaign for a request with a key, a UUID or
// empty for none. A key that has a campaign gives that one, with created false.
func (s *Store) CreateCampaignOnce(ctx context.Context, brief, key string) (c Campaign, created bool, err error) {
	var stored any // NULL: no key
	if key != "" {
		stored = key
	}
	// One statement decides, so that of requests at the same time one stores.
	c, err = scanCampaign(s.pool.QueryRow(ctx, `INSERT INTO campaigns (brief, request_key) VALUES ($1, $2)
		ON CONFLICT (request_key) DO NOTHING RETURNING `+campaignColumns, brief, stored))
	switch {
	case err == nil:
		return c, true, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return Campaign{}, false, fmt.Errorf("create campaign: %w", err)
	}
	c, err = s.CampaignOfKey(ctx, brief, key)
	return c, false, err
}

// CampaignOfKey is the campaign that a request with key has stored for brief:
// ErrNoCampaign if the key has none, ErrKeyReused if it has another brief.
func (s *Store) CampaignOfKey(ctx context.Context, brief, key string) (Campaign, error) {
	c, err := scanCampaign(s.pool.QueryRow(ctx,
		"SELECT "+campaignColumns+" FROM campaigns WHERE request_key = $1", key))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Campaign{}, ErrNoCampaign
	case err != nil:
		return Campaign{}, fmt.Errorf("read the campaign of a key: %w", err)
	case c.Brief != brief:
		return Campaign{}, ErrKeyReused
	}
	return c, nil
}

// speedWindow is the time the speed of a channel is the mean of.
const speedWindow = 5 * time.Second

// shownState is the state a message m is counted in. An open one is uncertain
// until a definite answer once an earlier request of it may have arrived: one
// without an answer, or without an outcome although a later attempt exists or
// its lease has ended. The stored state stays "sending".
const shownState = `CASE WHEN m.state = 'sending' AND EXISTS (SELECT FROM attempts a
	WHERE a.message_id = m.id AND (a.outcome IN ('unknown', 'unavailable') OR a.outcome IS NULL
		AND (a.number < m.attempt OR m.next_at <= (SELECT steady_now()))))
	THEN 'uncertain' ELSE m.state END`

// numbersOf counts the messages of a channel for progressOfCampaign, in the order
// ChannelProgress.fields has. The last one is how many were accepted within
// speedWindow, $2.
func numbersOf(channel string) string {
	counted := func(which string) string {
		return "count(*) FILTER (WHERE m.channel = '" + channel + "' AND " + which + "), "
	}
	var sql string
	for _, state := range []string{"queued", "sending", "sent", "failed", "skipped", "uncertain", "cancelled"} {
		sql += counted("m.shown = '" + state + "'")
	}
	return sql + counted(`m.state = 'sent' AND EXISTS (SELECT FROM attempts a
		WHERE a.message_id = m.id AND a.number = m.attempt
			AND a.ended_at > clock_timestamp() - $2::interval AND a.ended_at <= clock_timestamp())`)
}

func (p *ChannelProgress) fields(accepted *int) []any {
	return []any{&p.Queued, &p.Sending, &p.Sent, &p.Failed, &p.Skipped, &p.Uncertain, &p.Cancelled, accepted}
}

// progressOfCampaign counts the messages of the campaign it is joined to, each
// in one state. In the statement that reads the campaign it shares that snapshot:
// the numbers add up to those of the receipt, and none is told as final before it
// is.
var progressOfCampaign = `LATERAL (SELECT ` + numbersOf("sms") + numbersOf("email") + `
		EXISTS (SELECT FROM campaign_stops s WHERE s.campaign_id = campaigns.id),
		count(*) FILTER (WHERE m.state = 'sending' AND m.shown = 'uncertain')
	FROM (SELECT m.id, m.channel, m.attempt, m.state, ` + shownState + ` AS shown
		FROM messages m WHERE m.campaign_id = campaigns.id
		OFFSET 0) m) AS progress` // OFFSET 0: shown is worked out once for a message

// Campaign returns the campaign with id. With ErrDamagedRule it returns the
// campaign without a rule.
func (s *Store) Campaign(ctx context.Context, id int64) (Campaign, error) {
	var rule []byte
	var by ByChannel
	var smsAccepted, emailAccepted int
	var stopped bool
	var uncertainOpen int
	more := append([]any{&rule}, by.SMS.fields(&smsAccepted)...)
	more = append(append(more, by.Email.fields(&emailAccepted)...), &stopped, &uncertainOpen)
	c, err := scanCampaign(s.pool.QueryRow(ctx, "SELECT "+campaignColumns+`, rule, progress.*
		FROM campaigns, `+progressOfCampaign+` WHERE id = $1`, id, speedWindow), more...)
	if c.Receipt != nil {
		by.SMS.PerSecond = float64(smsAccepted) / speedWindow.Seconds()
		by.Email.PerSecond = float64(emailAccepted) / speedWindow.Seconds()
		p := by.total(stopped)
		p.UncertainOpen = uncertainOpen
		// An approval has at least one message.
		p.Completed = c.Receipt.SMS+c.Receipt.Email > 0 && p.Queued+p.Sending+p.UncertainOpen == 0
		c.Progress, c.ByChannel = &p, &by
		c.SendState = sendState(!p.Completed, stopped, p.Cancelled > 0)
	}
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

// total adds up the channels.
func (b ByChannel) total(stopped bool) Progress {
	return Progress{
		Queued: b.SMS.Queued + b.Email.Queued, Sending: b.SMS.Sending + b.Email.Sending,
		Sent: b.SMS.Sent + b.Email.Sent, Failed: b.SMS.Failed + b.Email.Failed,
		Skipped: b.SMS.Skipped + b.Email.Skipped, Uncertain: b.SMS.Uncertain + b.Email.Uncertain,
		Cancelled: b.SMS.Cancelled + b.Email.Cancelled, Stopped: stopped,
	}
}

// sendState is where the sending stands. A stop that cancelled nothing leaves a
// completed campaign.
func sendState(open, stopped, cancelled bool) SendState {
	switch {
	case open && stopped:
		return SendStopping
	case open:
		return SendRunning
	case cancelled:
		return SendStopped
	}
	return SendCompleted
}

// Campaigns returns every campaign, the newest first, without rules.
func (s *Store) Campaigns(ctx context.Context) ([]Campaign, error) {
	// The open messages are few and have an index; only a stopped campaign can
	// have cancelled ones. All in one statement, so that they fit together.
	rows, err := s.pool.Query(ctx, `WITH open AS MATERIALIZED (
			SELECT DISTINCT campaign_id FROM messages WHERE state IN ('queued', 'sending')
		), stopped AS MATERIALIZED (
			SELECT campaign_id, EXISTS (SELECT FROM messages m
				WHERE m.campaign_id = s.campaign_id AND m.state = 'cancelled') AS cancelled
			FROM campaign_stops s
		)
		SELECT `+campaignColumns+`,
			EXISTS (SELECT FROM open o WHERE o.campaign_id = campaigns.id),
			EXISTS (SELECT FROM stopped s WHERE s.campaign_id = campaigns.id),
			EXISTS (SELECT FROM stopped s WHERE s.campaign_id = campaigns.id AND s.cancelled)
		FROM campaigns ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list campaigns: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Campaign, error) {
		var open, stopped, cancelled bool
		c, err := scanCampaign(row, &open, &stopped, &cancelled)
		if c.Receipt != nil {
			c.SendState = sendState(open, stopped, cancelled)
		}
		return c, err
	})
	if err != nil {
		return nil, fmt.Errorf("list campaigns: %w", err)
	}
	return list, nil
}

// FinishAttempt stores what an attempt of a campaign ended with, unless the
// attempt is over: its end has passed or another one has started.
func (s *Store) FinishAttempt(ctx context.Context, id int64, attempt int, o Outcome) error {
	if o.State == Question && len(o.Questions) > 0 {
		return s.ask(ctx, id, attempt, o.Questions)
	}
	on := content.Channels{SMS: true, Email: true}
	if o.Channels != nil {
		on = *o.Channels
	}
	var rule []byte
	by := ""
	if o.State == Ready {
		by = s.Model
		var err error
		if rule, err = encodeRule(o.Rule); err != nil {
			return fmt.Errorf("finish campaign %d: %w", id, err)
		}
	}
	tag, err := s.pool.Exec(ctx, `UPDATE campaigns SET state = $3, rule = $4, message = $5,
			sms_on = $6, email_on = $7, channels_stated = $8, turkish_stated = $9, tone = $10,
			segment_by = $11
		WHERE id = $1 AND attempt = $2 AND state = 'preparing' AND attempt_ends_at > steady_now()`,
		id, attempt, o.State, rule, o.Message, on.SMS, on.Email, o.Channels != nil, o.Turkish, o.Tone, by)
	if err != nil {
		return fmt.Errorf("finish campaign %d: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrAttemptOver
	}
	return nil
}

// ClaimAttempt starts a new attempt of a campaign that may be tried again: of
// any that is neither ready, nor still being prepared, nor waiting for answers,
// nor to be rewritten.
func (s *Store) ClaimAttempt(ctx context.Context, id int64) (Campaign, error) {
	// The conditions are checked again on the row as another claim left it, so
	// only one of several claims wins. The end is set by the steady clock.
	c, err := scanCampaign(s.pool.QueryRow(ctx, `UPDATE campaigns
		SET state = 'preparing', rule = NULL, message = '', attempt = attempt + 1,
		    attempt_ends_at = steady_now() + interval '70 seconds'
		WHERE id = $1 AND `+retryable+` RETURNING `+campaignColumns, id))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if _, err := s.Campaign(ctx, id); errors.Is(err, ErrNoCampaign) {
			return Campaign{}, ErrNoCampaign
		}
		return Campaign{}, ErrNotRetryable
	case err != nil:
		return Campaign{}, fmt.Errorf("claim campaign %d: %w", id, err)
	}
	return c, nil
}

// retryable selects a campaign that may be tried again.
const retryable = `state NOT IN ('ready', 'rewrite') AND NOT unanswered
	AND (state <> 'preparing' OR attempt_ends_at <= steady_now())`

// CheckAttempt is nil if ClaimAttempt would take campaign id now, else
// ErrNoCampaign or ErrNotRetryable. It changes nothing.
func (s *Store) CheckAttempt(ctx context.Context, id int64) error {
	var would bool
	err := s.pool.QueryRow(ctx, "SELECT ("+retryable+") IS TRUE FROM campaigns WHERE id = $1", id).Scan(&would)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNoCampaign
	case err != nil:
		return fmt.Errorf("check campaign %d: %w", id, err)
	case !would:
		return ErrNotRetryable
	}
	return nil
}

// EndAttempt ends a running attempt without a result, so that the campaign can
// be tried again at once.
func (s *Store) EndAttempt(ctx context.Context, id int64, attempt int) error {
	_, err := s.pool.Exec(ctx, `UPDATE campaigns SET attempt_ends_at = steady_now()
		WHERE id = $1 AND attempt = $2 AND state = 'preparing' AND attempt_ends_at > steady_now()`, id, attempt)
	if err != nil {
		return fmt.Errorf("end the attempt of campaign %d: %w", id, err)
	}
	return nil
}
