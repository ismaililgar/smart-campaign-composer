package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// ChannelCounts is a number of people per channel.
type ChannelCounts struct {
	SMS   int
	Email int
	Total int // distinct people with a permission for at least one channel
}

// querier is the pool or a transaction.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// RecipientCounts says how many people a segment rule reaches.
type RecipientCounts struct {
	Selected  ChannelCounts // people matching the rule
	Reachable ChannelCounts // all people with a permission
	Everyone  bool          // the rule targets everyone who can be reached
}

// CountRecipients counts the people rule selects at the instant now. Only
// people who permit a channel are counted for it.
func (s *Store) CountRecipients(ctx context.Context, rule segment.Rule, now time.Time) (RecipientCounts, error) {
	return countRecipients(ctx, s.pool, rule, now)
}

func countRecipients(ctx context.Context, q querier, rule segment.Rule, now time.Time) (RecipientCounts, error) {
	root, ok := rule.Root()
	if !ok {
		return RecipientCounts{}, errors.New("count recipients: no rule")
	}
	b := sqlBuilder{today: calendar.Today(now)}
	matched := b.group(root)

	var c RecipientCounts
	err := q.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE matched AND sms),
		       count(*) FILTER (WHERE matched AND email),
		       count(*) FILTER (WHERE matched),
		       count(*) FILTER (WHERE sms),
		       count(*) FILTER (WHERE email),
		       count(*)
		FROM (SELECT `+smsAllowed+` AS sms, `+emailAllowed+` AS email, `+matched+` AS matched
		      FROM people p
		      WHERE `+smsAllowed+` OR `+emailAllowed+`) AS reachable`, b.args...).
		Scan(&c.Selected.SMS, &c.Selected.Email, &c.Selected.Total,
			&c.Reachable.SMS, &c.Reachable.Email, &c.Reachable.Total)
	if err != nil {
		return RecipientCounts{}, fmt.Errorf("count recipients: %w", err)
	}
	// Judged by the result, so that no wording of a rule that covers all of
	// them goes unnoticed.
	c.Everyone = rule.IsEveryone() || c.Reachable.Total > 0 && c.Selected.Total == c.Reachable.Total
	return c, nil
}

// Selected returns the ids of the people rule selects at the instant now, in
// order, whether they permit a channel or not. The eval compares rules by it.
func (s *Store) Selected(ctx context.Context, rule segment.Rule, now time.Time) ([]int64, error) {
	root, ok := rule.Root()
	if !ok {
		return nil, errors.New("selected people: no rule")
	}
	b := sqlBuilder{today: calendar.Today(now)}
	rows, err := s.pool.Query(ctx, "SELECT p.id FROM people p WHERE "+b.group(root)+" ORDER BY p.id", b.args...)
	if err != nil {
		return nil, fmt.Errorf("selected people: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("selected people: %w", err)
	}
	return ids, nil
}
