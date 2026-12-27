package db

import (
	"context"
	"errors"
	"fmt"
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

// repeats returns the approved campaigns with the brief or the rule of c.
func repeats(ctx context.Context, q querier, c Campaign) ([]Repeat, error) {
	rule, err := encodeRule(c.Rule)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `SELECT id, approved_at, brief, rule = $2::jsonb FROM campaigns
		WHERE approved_at IS NOT NULL AND id <> $1 ORDER BY id`, c.ID, rule)
	if err != nil {
		return nil, fmt.Errorf("read the approved campaigns: %w", err)
	}
	var found []Repeat
	var r Repeat
	var brief string
	_, err = pgx.ForEachRow(rows, []any{&r.ID, &r.ApprovedAt, &brief, &r.SameRule}, func() error {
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

// sameBrief compares two briefs without their case and spaces. Both ways of
// lowering are tried: İ and I are i and ı in Turkish words, I is i in others.
func sameBrief(a, b string) bool {
	a, b = strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " ")
	turkish := func(s string) string { return strings.ToLowerSpecial(unicode.TurkishCase, s) }
	return turkish(a) == turkish(b) || strings.ToLower(a) == strings.ToLower(b)
}

var errNotImplemented = errors.New("not implemented")

// Approve approves the campaign and queues its messages.
func (s *Store) Approve(ctx context.Context, id int64, a Approval, now time.Time) (Receipt, error) {
	return Receipt{}, errNotImplemented
}
