package db

// This file turns a segment rule and the channel permissions into SQL
// conditions on "people p". Counting and, later, fixing the recipient list use
// the same conditions.

import (
	"fmt"
	"strings"

	"campaign-composer/internal/segment"
)

// The permission of each channel. No rule can widen them.
const (
	smsAllowed   = "p.sms_permission"
	emailAllowed = "p.email_permission"
)

// sqlArgs collects the query parameters. Every value of a rule goes through it,
// so none becomes part of the SQL text.
type sqlArgs []any

func (a *sqlArgs) add(value any) string {
	*a = append(*a, value)
	return fmt.Sprintf("$%d", len(*a))
}

func groupSQL(g segment.Group, args *sqlArgs) string {
	if len(g.Children) == 0 {
		return "TRUE" // only the rule that targets everyone has an empty group
	}
	parts := make([]string, len(g.Children))
	for i, child := range g.Children {
		switch n := child.(type) {
		case segment.Group:
			parts[i] = groupSQL(n, args)
		case segment.Condition:
			parts[i] = conditionSQL(n, args)
		}
	}
	return "(" + strings.Join(parts, " AND ") + ")"
}

func conditionSQL(c segment.Condition, args *sqlArgs) string {
	switch c.Field {
	case segment.City:
		in := "p.city = ANY(" + args.add([]string(c.Value.(segment.Cities))) + ")"
		return negateIf(c.Operator == segment.NotIn, in)
	}
	return "FALSE"
}

func negateIf(negate bool, sql string) string {
	if negate {
		return "NOT " + sql
	}
	return sql
}
