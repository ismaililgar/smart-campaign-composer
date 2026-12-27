package db

// This file turns a segment rule and the channel permissions into SQL
// conditions on "people p". Counting and, later, fixing the recipient list use
// the same conditions.

import (
	"fmt"
	"strings"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// The permission of each channel. No rule can widen them.
const (
	smsAllowed   = "p.sms_permission"
	emailAllowed = "p.email_permission"
)

// sqlBuilder writes the condition of one rule, evaluated on the day today.
type sqlBuilder struct {
	today calendar.Date
	args  []any
}

// arg makes value a query parameter. Every value of a rule goes through it, so
// none becomes part of the SQL text.
func (b *sqlBuilder) arg(value any) string {
	b.args = append(b.args, value)
	return fmt.Sprintf("$%d", len(b.args))
}

// since is the period "the last n days": today and the n calendar days before
// it.
func (b *sqlBuilder) since(n int) segment.DateRange {
	today := b.today
	first := today.AddDays(-n)
	return segment.DateRange{From: &first, To: &today}
}

// during limits the column at to the days of r, both ends included.
func (b *sqlBuilder) during(at string, r segment.DateRange) string {
	var sql string
	if r.From != nil {
		sql += " AND " + at + " >= " + b.arg(r.From.Start())
	}
	if r.To != nil {
		sql += " AND " + at + " < " + b.arg(r.To.AddDays(1).Start())
	}
	return sql
}

func (b *sqlBuilder) group(g segment.Group) string {
	if len(g.Children) == 0 {
		return "TRUE" // only the rule that targets everyone has an empty group
	}
	parts := make([]string, len(g.Children))
	for i, child := range g.Children {
		switch n := child.(type) {
		case segment.Group:
			parts[i] = b.group(n)
		case segment.Condition:
			parts[i] = b.condition(n)
		}
	}
	operator := " AND "
	if g.Connective == segment.Or {
		operator = " OR "
	}
	return "(" + strings.Join(parts, operator) + ")"
}

func (b *sqlBuilder) condition(c segment.Condition) string {
	switch c.Field {
	case segment.City:
		in := "p.city = ANY(" + b.arg([]string(c.Value.(segment.Cities))) + ")"
		return negateIf(c.Operator == segment.NotIn, in)
	case segment.CartAdded:
		if c.Operator == segment.InDates || c.Operator == segment.NotInDates {
			added := "EXISTS (SELECT FROM cart_additions c WHERE c.person_id = p.id" +
				b.during("c.added_at", c.Value.(segment.DateRange)) + ")"
			return negateIf(c.Operator == segment.NotInDates, added)
		}
		if c.Operator == segment.Ever || c.Operator == segment.Never {
			added := "EXISTS (SELECT FROM cart_additions c WHERE c.person_id = p.id)"
			return negateIf(c.Operator == segment.Never, added)
		}
		return b.lastDays(c, "c.added_at", "EXISTS (SELECT FROM cart_additions c WHERE c.person_id = p.id%s)")
	case segment.Purchased:
		if c.Operator == segment.InDates || c.Operator == segment.NotInDates {
			ordered := "EXISTS (SELECT FROM orders o WHERE o.person_id = p.id" +
				b.during("o.ordered_at", c.Value.(segment.DateRange)) + ")"
			return negateIf(c.Operator == segment.NotInDates, ordered)
		}
		return b.lastDays(c, "o.ordered_at", "EXISTS (SELECT FROM orders o WHERE o.person_id = p.id%s)")
	case segment.Registered:
		if day, exact := c.Value.(calendar.Date); exact {
			if c.Operator == segment.OnOrAfter {
				return "p.registered_at >= " + b.arg(day.Start())
			}
			return "p.registered_at < " + b.arg(day.AddDays(1).Start())
		}
		return b.lastDays(c, "p.registered_at", "(TRUE%s)")
	case segment.PurchasedAfterLastCart:
		if c.Operator == segment.Yes {
			return orderedAfterLastCart // false without a cart: max is NULL
		}
		// Someone who never filled a cart is neither yes nor no.
		return "(EXISTS (SELECT FROM cart_additions c WHERE c.person_id = p.id) AND NOT " + orderedAfterLastCart + ")"
	case segment.OrderCount:
		return b.total(c, "count(*)", "orders o", "o.ordered_at")
	case segment.CartCount:
		return b.total(c, "count(*)", "cart_additions o", "o.added_at")
	case segment.TotalSpent:
		return b.total(c, "coalesce(sum(o.total_kurus), 0)", "orders o", "o.ordered_at")
	case segment.LargestOrder:
		return b.total(c, "coalesce(max(o.total_kurus), 0)", "orders o", "o.ordered_at")
	}
	return "FALSE"
}

// comparisons is the SQL of each comparison operator.
var comparisons = map[segment.Operator]string{
	segment.Greater: ">",
	segment.AtLeast: ">=",
	segment.Less:    "<",
	segment.AtMost:  "<=",
	segment.Equal:   "=",
}

// total compares an aggregate over the person's rows of table, which happened
// at the column at. It is a subquery, not a join, so that other conditions
// cannot multiply the rows.
func (b *sqlBuilder) total(c segment.Condition, aggregate, table, at string) string {
	sql := "(SELECT " + aggregate + " FROM " + table + " WHERE o.person_id = p.id"
	if c.LastDays != nil {
		sql += b.during(at, b.since(*c.LastDays))
	}
	if c.Dates != nil {
		sql += b.during(at, *c.Dates)
	}
	sql += ")"
	return sql + " " + comparisons[c.Operator] + " " + b.arg(int64(c.Value.(segment.Number)))
}

// orderedAfterLastCart is true only for an order strictly later than the last
// cart addition.
const orderedAfterLastCart = `EXISTS (SELECT FROM orders o WHERE o.person_id = p.id
	AND o.ordered_at > (SELECT max(c.added_at) FROM cart_additions c WHERE c.person_id = p.id))`

// lastDays fills happened, a condition that takes the limits of the column at,
// for a "did or did not in the last N days" condition.
func (b *sqlBuilder) lastDays(c segment.Condition, at, happened string) string {
	sql := fmt.Sprintf(happened, b.during(at, b.since(int(c.Value.(segment.Number)))))
	return negateIf(c.Operator == segment.NotInLastDays, sql)
}

func negateIf(negate bool, sql string) string {
	if negate {
		return "NOT " + sql
	}
	return sql
}
