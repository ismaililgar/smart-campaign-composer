// Package segment holds the segment rule: the conditions that
// say which people a campaign targets. It knows nothing about where a rule
// comes from or how it is counted.
package segment

import (
	"slices"

	"campaign-composer/internal/calendar"
)

// Node is a Group or a Condition.
type Node interface{ isNode() }

// Connective joins the children of a group.
type Connective string

const (
	And Connective = "and"
	Or  Connective = "or"
)

// Group joins conditions and other groups.
type Group struct {
	Connective Connective
	Children   []Node
}

// Field is what a condition looks at.
type Field string

const (
	City                   Field = "city"
	CartAdded              Field = "cart_added"
	Purchased              Field = "purchased"
	PurchasedAfterLastCart Field = "purchased_after_last_cart"
	OrderCount             Field = "order_count"
	TotalSpent             Field = "total_spent" // in cents
	Registered             Field = "registered"
	LargestOrder           Field = "largest_order" // in cents, 0 without orders
	CartCount              Field = "cart_count"
)

// Operator compares a field with a value.
type Operator string

const (
	In            Operator = "in"
	NotIn         Operator = "not_in"
	InLastDays    Operator = "in_last_days"
	NotInLastDays Operator = "not_in_last_days"
	Yes           Operator = "yes"
	No            Operator = "no"
	Greater       Operator = "gt"
	AtLeast       Operator = "gte"
	Less          Operator = "lt"
	AtMost        Operator = "lte"
	Equal         Operator = "eq"
	OnOrAfter     Operator = "on_or_after"
	OnOrBefore    Operator = "on_or_before"
	Ever          Operator = "ever"
	Never         Operator = "never"
	InDates       Operator = "in_dates"
	NotInDates    Operator = "not_in_dates"
)

// Value is what a condition compares with: Cities, Number, a calendar.Date, a
// DateRange or nil, depending on the field and the operator.
type Value any

// Cities is a list of province names.
type Cities []string

// Number is a count, a number of days or an amount in cents (1/100 lira).
type Number int64

// DateRange is the days from From to To, both included. One end may be nil.
type DateRange struct {
	From, To *calendar.Date
}

// Condition is one comparison.
type Condition struct {
	Field    Field
	Operator Operator
	Value    Value
	// LastDays and Dates limit the fields that total orders or cart additions to
	// a period. At most one is set; neither means all time.
	LastDays *int
	Dates    *DateRange
}

func (Group) isNode()     {}
func (Condition) isNode() {}

// Rule is a validated segment rule. Its zero value is no rule at all.
type Rule struct {
	root *Group
}

// Code names what is wrong with a part of a rule.
type Code string

// Violation is one problem in a rule.
type Violation struct {
	Path    []int // child indexes from the root
	Code    Code
	Message string
}

// Violations is every problem found in a rule.
type Violations []Violation

func (v Violations) Error() string {
	return "invalid segment rule"
}

// New validates the tree and returns it as a rule.
// The caller must not change the tree while New runs.
func New(root Group) (Rule, error) {
	var v validator
	v.group(root, nil)
	if len(v.violations) > 0 {
		return Rule{}, v.violations
	}
	kept := clone(root)
	return Rule{root: &kept}, nil
}

// Everyone returns the rule without conditions.
// It is the only way to get one: New rejects an empty group.
func Everyone() Rule {
	return Rule{root: &Group{Connective: And}}
}

// Root returns a copy of the rule tree, for whoever has to evaluate it. It is
// false for the zero Rule. The root of Everyone has no children.
func (r Rule) Root() (Group, bool) {
	if r.root == nil {
		return Group{}, false
	}
	return clone(*r.root), true
}

// IsEveryone reports whether the rule has no conditions.
func (r Rule) IsEveryone() bool {
	return r.root != nil && len(r.root.Children) == 0
}

// clone copies a valid tree with everything it points to.
func clone(g Group) Group {
	children := make([]Node, len(g.Children))
	for i, child := range g.Children {
		switch n := child.(type) {
		case Group:
			children[i] = clone(n)
		case Condition:
			switch value := n.Value.(type) {
			case Cities:
				n.Value = slices.Clone(value)
			case DateRange:
				n.Value = cloneRange(value)
			}
			if n.Dates != nil {
				dates := cloneRange(*n.Dates)
				n.Dates = &dates
			}
			if n.LastDays != nil {
				days := *n.LastDays
				n.LastDays = &days
			}
			children[i] = n
		}
	}
	g.Children = children
	return g
}

func cloneRange(r DateRange) DateRange {
	return DateRange{From: cloneDate(r.From), To: cloneDate(r.To)}
}

func cloneDate(d *calendar.Date) *calendar.Date {
	if d == nil {
		return nil
	}
	day := *d
	return &day
}
