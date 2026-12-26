package db

import (
	"context"
	"errors"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// ChannelCounts is a number of people per channel.
type ChannelCounts struct {
	SMS   int
	Email int
	Total int // distinct people with a permission for at least one channel
}

// RecipientCounts says how many people a segment rule reaches.
type RecipientCounts struct {
	Selected  ChannelCounts // people matching the rule
	Reachable ChannelCounts // all people
	Everyone  bool          // the rule targets everyone who can be reached
}

// CountRecipients counts the people rule selects at the instant now. Only
// people who permit a channel are counted for it.
func (s *Store) CountRecipients(ctx context.Context, rule segment.Rule, now time.Time) (RecipientCounts, error) {
	root, ok := rule.Root()
	if !ok {
		return RecipientCounts{}, errors.New("count recipients: no rule")
	}
	b := sqlBuilder{today: calendar.Today(now)}
	matched := b.group(root)

	var c RecipientCounts
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE sms),
		       count(*) FILTER (WHERE email),
		       count(*)
		FROM (SELECT `+smsAllowed+` AS sms, `+emailAllowed+` AS email, `+matched+` AS matched
		      FROM people p
		      WHERE `+smsAllowed+` OR `+emailAllowed+`) AS reachable
		WHERE matched`, b.args...).
		Scan(&c.Selected.SMS, &c.Selected.Email, &c.Selected.Total)
	return c, err
}
