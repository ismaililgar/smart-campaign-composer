package segment

// What the tests in segment_test need to see of the inside.
var (
	Operators = operators
	HasPeriod = hasPeriod
)

// Held returns the tree inside the rule, not a copy of it.
func Held(r Rule) *Group { return r.root }
