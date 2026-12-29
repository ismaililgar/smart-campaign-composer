package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/content"
)

// Preview is what the marketer is about to approve.
type Preview struct {
	RecipientCounts
	List    string         // names the people and channels
	TooLong map[string]int // field to the people for whom it is too long
	Repeats []Repeat
	Samples []Sample // at most three
}

// Sample is what one person of the list would get. A text they do not get is
// empty.
type Sample struct{ Name, SMS, Subject, Body string }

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

// recipientList writes the people of campaign c and their channels, one row for
// each message an approval at the instant now would queue. The columns are
// person_id, channel, address, subject and body, the texts filled with the
// person's values. It returns the query and its parameters.
func recipientList(c Campaign, now time.Time) (string, []any, error) {
	root, ok := c.Rule.Root()
	if !ok {
		return "", nil, errors.New("no rule")
	}
	b := sqlBuilder{today: calendar.Today(now)}
	matched := b.group(root)
	fill := func(template string) string {
		return "replace(replace(replace(" + b.arg(template) + "::text, '{{first_name}}', p.first_name), " +
			"'{{last_name}}', p.last_name), '{{city}}', p.city)"
	}
	return `SELECT p.id AS person_id, m.channel, m.address, m.subject, m.body
		FROM people p CROSS JOIN LATERAL (VALUES
			('sms', p.phone, '', ` + fill(c.Texts.SMS) + `, ` + b.arg(c.Channels.SMS) + `::boolean AND ` + smsAllowed + `),
			('email', p.email, ` + fill(c.Texts.Subject) + `, ` + fill(c.Texts.Body) + `, ` +
		b.arg(c.Channels.Email) + `::boolean AND ` + emailAllowed + `)
		) AS m(channel, address, subject, body, allowed)
		WHERE m.allowed AND ` + matched, b.args, nil
}

// listName names the rows of person_id and channel, whatever their order.
const listName = `md5(coalesce(string_agg(person_id::text || ' ' || channel, ',' ORDER BY person_id, channel), ''))`

// Preview says what an approval of the campaign would do at the instant now.
func (s *Store) Preview(ctx context.Context, id int64, now time.Time) (Preview, error) {
	// One snapshot, so that the numbers shown belong to the list.
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Preview{}, fmt.Errorf("preview campaign %d: %w", id, err)
	}
	defer tx.Rollback(ctx)

	c, err := campaignForApproval(ctx, tx, id, "")
	if err != nil {
		return Preview{}, err
	}
	p := Preview{TooLong: map[string]int{}}
	if p.RecipientCounts, err = countRecipients(ctx, tx, c.Rule, now); err != nil {
		return Preview{}, fmt.Errorf("preview campaign %d: %w", id, err)
	}
	if p.List, p.TooLong, err = measure(ctx, tx, c, now); err != nil {
		return Preview{}, fmt.Errorf("preview campaign %d: %w", id, err)
	}
	if p.Repeats, err = repeats(ctx, tx, c); err != nil {
		return Preview{}, fmt.Errorf("preview campaign %d: %w", id, err)
	}
	if p.Samples, err = samples(ctx, tx, c, now); err != nil {
		return Preview{}, fmt.Errorf("preview campaign %d: %w", id, err)
	}
	return p, nil
}

// campaignForApproval reads a campaign with a ready segment and its rule. lock
// is a locking clause or empty.
func campaignForApproval(ctx context.Context, q querier, id int64, lock string) (Campaign, error) {
	var rule []byte
	c, err := scanCampaign(q.QueryRow(ctx,
		"SELECT "+campaignColumns+", rule FROM campaigns WHERE id = $1 "+lock, id), &rule)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Campaign{}, ErrNoCampaign
	case err != nil:
		return Campaign{}, fmt.Errorf("read campaign %d: %w", id, err)
	case c.State != Ready:
		return Campaign{}, ErrNotReady
	}
	if c.Rule, err = decodeRule(rule); err != nil {
		return Campaign{}, fmt.Errorf("campaign %d: %w: %v", id, ErrDamagedRule, err)
	}
	return c, nil
}

// measure names the recipient list of c and counts, for each field, the people
// whose text is over its limit.
func measure(ctx context.Context, q querier, c Campaign, now time.Time) (list string, tooLong map[string]int, err error) {
	query, args, err := recipientList(c, now)
	if err != nil {
		return "", nil, err
	}
	n := len(args)
	args = append(args, content.MaxSMS, content.MaxSubject, content.MaxBody)
	var sms, subject, body int
	err = q.QueryRow(ctx, fmt.Sprintf(`SELECT %s,
		count(*) FILTER (WHERE channel = 'sms' AND char_length(body) > $%d),
		count(*) FILTER (WHERE channel = 'email' AND char_length(subject) > $%d),
		count(*) FILTER (WHERE channel = 'email' AND char_length(body) > $%d)
		FROM (%s) AS listed`, listName, n+1, n+2, n+3, query), args...).Scan(&list, &sms, &subject, &body)
	if err != nil {
		return "", nil, fmt.Errorf("measure the list: %w", err)
	}
	tooLong = map[string]int{}
	for field, people := range map[string]int{"sms": sms, "subject": subject, "body": body} {
		if people > 0 {
			tooLong[field] = people
		}
	}
	return list, tooLong, nil
}

// samples returns the people of the list with the longest SMS, subject and body,
// in this order, filled up with others to three. Of equal ones it is always the
// same, so that the page does not change from one look to the next.
func samples(ctx context.Context, q querier, c Campaign, now time.Time) ([]Sample, error) {
	query, args, err := recipientList(c, now)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `WITH gets AS (
			SELECT person_id, max(body) FILTER (WHERE channel = 'sms') AS sms,
				max(subject) FILTER (WHERE channel = 'email') AS subject,
				max(body) FILTER (WHERE channel = 'email') AS body
			FROM (`+query+`) AS listed WHERE body <> '' GROUP BY person_id),
		ranked AS (
			SELECT *, row_number() OVER (ORDER BY char_length(sms) DESC NULLS LAST, person_id) AS by_sms,
				row_number() OVER (ORDER BY char_length(subject) DESC NULLS LAST, person_id) AS by_subject,
				row_number() OVER (ORDER BY char_length(body) DESC NULLS LAST, person_id) AS by_body
			FROM gets)
		SELECT p.first_name || ' ' || p.last_name, coalesce(r.sms, ''), coalesce(r.subject, ''), coalesce(r.body, '')
		FROM ranked r JOIN people p ON p.id = r.person_id
		ORDER BY CASE WHEN by_sms = 1 AND r.sms IS NOT NULL THEN 1
			WHEN by_subject = 1 AND r.subject IS NOT NULL THEN 2
			WHEN by_body = 1 AND r.body IS NOT NULL THEN 3
			ELSE 4 END, r.person_id
		LIMIT 3`, args...)
	if err != nil {
		return nil, fmt.Errorf("read the samples: %w", err)
	}
	// Nil without a row, as the repeats are.
	found, err := pgx.AppendRows([]Sample(nil), rows, pgx.RowToStructByPos[Sample])
	if err != nil {
		return nil, fmt.Errorf("read the samples: %w", err)
	}
	return found, nil
}

// repeats returns the approved campaigns with the brief or the rule of c.
func repeats(ctx context.Context, q querier, c Campaign) ([]Repeat, error) {
	encoded, err := encodeRule(c.Rule)
	if err != nil {
		return nil, err
	}
	rule, err := canonicalRule(encoded)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `SELECT id, approved_at, brief, rule FROM campaigns
		WHERE approved_at IS NOT NULL AND id <> $1 ORDER BY id`, c.ID)
	if err != nil {
		return nil, fmt.Errorf("read the approved campaigns: %w", err)
	}
	var found []Repeat
	var r Repeat
	var brief string
	var stored []byte
	_, err = pgx.ForEachRow(rows, []any{&r.ID, &r.ApprovedAt, &brief, &stored}, func() error {
		other, err := canonicalRule(stored)
		if err != nil {
			return fmt.Errorf("campaign %d: %w", r.ID, err)
		}
		r.SameRule = other == rule
		r.SameBrief = sameBrief(brief, c.Brief)
		if r.SameBrief || r.SameRule {
			found = append(found, r)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the approved campaigns: %w", err)
	}
	return found, nil
}

// canonicalRule writes a stored rule so that the order of the conditions, groups
// and cities makes no difference: every list in it is sorted, the inner ones
// first. It is for comparing only; rules are stored as they were proposed.
func canonicalRule(stored []byte) (string, error) {
	var rule any
	if err := json.Unmarshal(stored, &rule); err != nil {
		return "", fmt.Errorf("read a rule: %w", err)
	}
	var write func(any) string
	write = func(v any) string {
		switch v := v.(type) {
		case []any:
			parts := make([]string, len(v))
			for i, item := range v {
				parts[i] = write(item)
			}
			slices.Sort(parts)
			return "[" + strings.Join(parts, ",") + "]"
		case map[string]any:
			parts := make([]string, 0, len(v))
			for _, key := range slices.Sorted(maps.Keys(v)) {
				parts = append(parts, strconv.Quote(key)+":"+write(v[key]))
			}
			return "{" + strings.Join(parts, ",") + "}"
		}
		return fmt.Sprintf("%#v", v)
	}
	return write(rule), nil
}

// sameBrief compares two briefs without their case and spaces. Both ways of
// lowering are tried: İ and I are i and ı in Turkish words, I is i in others.
func sameBrief(a, b string) bool {
	a, b = strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " ")
	turkish := func(s string) string { return strings.ToLowerSpecial(unicode.TurkishCase, s) }
	return turkish(a) == turkish(b) || strings.ToLower(a) == strings.ToLower(b)
}

// approvalLock is the key of the lock that lets one approval run at a time: two
// campaigns of one wish then see each other.
const approvalLock = 5_000_001

// Approve approves the campaign and queues its messages at the instant now, all
// or nothing. Approved already with the same version, it gives the first receipt.
func (s *Store) Approve(ctx context.Context, id int64, a Approval, now time.Time) (Receipt, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Receipt{}, fmt.Errorf("approve campaign %d: %w", id, err)
	}
	defer tx.Rollback(ctx) // of no effect after the commit

	// Always the shared lock first, then the row.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", approvalLock); err != nil {
		return Receipt{}, fmt.Errorf("approve campaign %d: %w", id, err)
	}
	c, err := campaignForApproval(ctx, tx, id, "FOR UPDATE")
	switch {
	case err != nil:
		return Receipt{}, err
	case c.Receipt != nil && a.Version == c.Version:
		return *c.Receipt, nil
	case c.Receipt != nil:
		return Receipt{}, ErrApproved
	case c.Content == ContentRunning:
		return Receipt{}, ErrContentRunning
	case a.Version != c.Version:
		return Receipt{}, ErrOldVersion
	case !c.Channels.SMS && !c.Channels.Email:
		return Receipt{}, ErrNoChannel
	case c.Channels.SMS && c.Texts.SMS == "",
		c.Channels.Email && (c.Texts.Subject == "" || c.Texts.Body == ""):
		return Receipt{}, ErrNoText
	}

	// The workers send every message of an approved campaign, so only those
	// queued here may be there. The lock on the campaign has waited for any that
	// was being added.
	var queuedBefore bool
	err = tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM messages WHERE campaign_id = $1)", id).Scan(&queuedBefore)
	switch {
	case err != nil:
		return Receipt{}, fmt.Errorf("approve campaign %d: %w", id, err)
	case queuedBefore:
		return Receipt{}, fmt.Errorf("approve campaign %d: it has messages already", id)
	}

	// Before the messages are written: the database refuses a text over a limit.
	_, tooLong, err := measure(ctx, tx, c, now)
	if err != nil {
		return Receipt{}, fmt.Errorf("approve campaign %d: %w", id, err)
	}
	if len(tooLong) > 0 {
		return Receipt{}, ErrTooLong
	}
	found, err := repeats(ctx, tx, c)
	if err != nil {
		return Receipt{}, fmt.Errorf("approve campaign %d: %w", id, err)
	}
	for _, r := range found {
		if !slices.Contains(a.Repeats, r.ID) {
			return Receipt{}, ErrRepeat
		}
	}

	receipt, list, err := queue(ctx, tx, c, now)
	switch {
	case err != nil:
		return Receipt{}, fmt.Errorf("approve campaign %d: %w", id, err)
	case receipt.SMS+receipt.Email == 0:
		return Receipt{}, ErrNobody
	// What was written is compared, not what was counted before it.
	case list != a.List:
		return Receipt{}, ErrListChanged
	}
	err = tx.QueryRow(ctx, "UPDATE campaigns SET approved_at = now() WHERE id = $1 RETURNING approved_at", id).
		Scan(&receipt.ApprovedAt)
	if err != nil {
		return Receipt{}, fmt.Errorf("approve campaign %d: %w", id, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Receipt{}, fmt.Errorf("approve campaign %d: %w", id, err)
	}
	return receipt, nil
}

// queue writes the messages of c, and returns how many of each channel and the
// name of the list that was written.
func queue(ctx context.Context, tx pgx.Tx, c Campaign, now time.Time) (receipt Receipt, list string, err error) {
	query, args, err := recipientList(c, now)
	if err != nil {
		return Receipt{}, "", err
	}
	args = append(args, c.ID)
	err = tx.QueryRow(ctx, fmt.Sprintf(`WITH added AS (
			INSERT INTO messages (campaign_id, person_id, channel, address, subject, body)
			SELECT $%d, person_id, channel, address, subject, body FROM (%s) AS listed
			RETURNING person_id, channel)
		SELECT %s, count(*) FILTER (WHERE channel = 'sms'), count(*) FILTER (WHERE channel = 'email') FROM added`,
		len(args), query, listName), args...).Scan(&list, &receipt.SMS, &receipt.Email)
	if err != nil {
		return Receipt{}, "", fmt.Errorf("queue the messages: %w", err)
	}
	return receipt, list, nil
}
