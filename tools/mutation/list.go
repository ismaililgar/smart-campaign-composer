package main

import "slices"

const (
	sqlFile      = "internal/db/segment_sql.go"
	countFile    = "internal/db/recipients.go"
	validateFile = "internal/segment/validate.go"
	describeFile = "internal/segment/describe.go"
	ruleFile     = "internal/segment/segment.go"
)

// listed are the faults written by hand. When the code they change moves on, the
// runner reports them as stale.
var listed = []mutant{
	// Days and periods.
	{"days are always 30", sqlFile, "AddDays(-n)", "AddDays(-30)"},
	{"days of last-N conditions are always 30", sqlFile, "b.since(int(c.Value.(segment.Number)))", "b.since(30)"},
	{"the period is always 30 days", sqlFile, "b.since(*c.LastDays)", "b.since(30)"},
	{"one day too many", sqlFile, "AddDays(-n)", "AddDays(-n-1)"},
	{"days are capped at a year", sqlFile, "AddDays(-n)", "AddDays(-min(n, 365))"},
	{"not in last days is ignored", sqlFile, "c.Operator == segment.NotInLastDays,", "false,"},

	{"the last days have no upper bound", sqlFile, "return segment.DateRange{From: &first, To: &today}", "return segment.DateRange{From: &first}"},
	{"the last days end before today", sqlFile, "return segment.DateRange{From: &first, To: &today}", "today = today.AddDays(-1)\n\treturn segment.DateRange{From: &first, To: &today}"},
	{"the last days end a day late", sqlFile, "return segment.DateRange{From: &first, To: &today}", "today = today.AddDays(1)\n\treturn segment.DateRange{From: &first, To: &today}"},

	// Fields.
	{"city in and not_in swapped", sqlFile, "c.Operator == segment.NotIn,", "c.Operator == segment.In,"},
	{"only the first city counts", sqlFile, "[]string(c.Value.(segment.Cities))", "[]string(c.Value.(segment.Cities))[:1]"},
	{"recent cart reads orders", sqlFile, `b.lastDays(c, "c.added_at", "EXISTS (SELECT FROM cart_additions c WHERE c.person_id = p.id%s)")`, `b.lastDays(c, "c.ordered_at", "EXISTS (SELECT FROM orders c WHERE c.person_id = p.id%s)")`},
	{"recent purchase reads carts", sqlFile, `b.lastDays(c, "o.ordered_at", "EXISTS (SELECT FROM orders o WHERE o.person_id = p.id%s)")`, `b.lastDays(c, "o.added_at", "EXISTS (SELECT FROM cart_additions o WHERE o.person_id = p.id%s)")`},
	{"recent cart of any person", sqlFile, `"EXISTS (SELECT FROM cart_additions c WHERE c.person_id = p.id%s)"`, `"EXISTS (SELECT FROM cart_additions c WHERE TRUE%s)"`},
	{"recent purchase of any person", sqlFile, `"EXISTS (SELECT FROM orders o WHERE o.person_id = p.id%s)"`, `"EXISTS (SELECT FROM orders o WHERE TRUE%s)"`},
	{"totals over everyone's orders", sqlFile, `" FROM " + table + " WHERE o.person_id = p.id"`, `" FROM " + table + " WHERE true"`},

	// Ever and never.
	{"never counts as ever", sqlFile, "negateIf(c.Operator == segment.Never, added)", "negateIf(false, added)"},
	{"ever and never swapped", sqlFile, "negateIf(c.Operator == segment.Never, added)", "negateIf(c.Operator == segment.Ever, added)"},
	{"ever looks at anyone's cart", sqlFile, `added := "EXISTS (SELECT FROM cart_additions c WHERE c.person_id = p.id)"`, `added := "EXISTS (SELECT FROM cart_additions c)"`},
	{"ever reads orders", sqlFile, `added := "EXISTS (SELECT FROM cart_additions c WHERE c.person_id = p.id)"`, `added := "EXISTS (SELECT FROM orders c WHERE c.person_id = p.id)"`},
	{"ever and never accept a value", validateFile, ", c.Operator == Ever, c.Operator == Never:", ":"},
	{"ever described as never", describeFile, `"Daha önce sepete ürün ekledi"`, `"Sepete hiç ürün eklemedi"`},
	{"never described as ever", describeFile, `"Sepete hiç ürün eklemedi"`, `"Daha önce sepete ürün ekledi"`},

	// Purchase after the last cart.
	{"after cart: order of any person", sqlFile, "FROM orders o WHERE o.person_id = p.id\n", "FROM orders o WHERE true\n"},
	{"after cart: cart of any person", sqlFile, "FROM cart_additions c WHERE c.person_id = p.id))`", "FROM cart_additions c))`"},
	{"after cart: anyone's cart is enough", sqlFile, `"(EXISTS (SELECT FROM cart_additions c WHERE c.person_id = p.id) AND`, `"(EXISTS (SELECT FROM cart_additions c) AND`},
	{"after cart: the first cart instead of the last", sqlFile, "max(c.added_at)", "min(c.added_at)"},
	{"after cart: no without a cart", sqlFile, "(EXISTS (SELECT FROM cart_additions c WHERE c.person_id = p.id) AND NOT", "(TRUE AND NOT"},
	{"after cart: the same instant counts", sqlFile, "AND o.ordered_at > (SELECT max", "AND o.ordered_at >= (SELECT max"},

	// Registration date.
	{"on_or_after excludes the first instant", sqlFile, `"p.registered_at >= " +`, `"p.registered_at > " +`},
	{"on_or_before includes the next instant", sqlFile, `"p.registered_at < " +`, `"p.registered_at <= " +`},
	{"on_or_before excludes the day", sqlFile, "day.AddDays(1).Start()", "day.Start()"},
	{"on_or_after and on_or_before swapped", sqlFile, "c.Operator == segment.OnOrAfter", "c.Operator == segment.OnOrBefore"},
	{"recent registration excludes the first instant", sqlFile, `b.lastDays(c, "p.registered_at", "(TRUE%s)")`, `strings.Replace(b.lastDays(c, "p.registered_at", "(TRUE%s)"), ">=", ">", 1)`},

	// Totals and comparisons. Summing in whole lira is left out: it was judged
	// equivalent to the real code.
	{"orders at the same instant count once", sqlFile, `"count(*)", "orders o"`, `"count(DISTINCT o.ordered_at)", "orders o"`},
	{"spending is the largest order", sqlFile, "sum(o.total_kurus)", "max(o.total_kurus)"},
	{"equal amounts are summed once", sqlFile, "sum(o.total_kurus)", "sum(DISTINCT o.total_kurus)"},
	{"no orders is not zero spending", sqlFile, "coalesce(sum(o.total_kurus), 0)", "sum(o.total_kurus)"},
	{"gt compares as gte", sqlFile, `segment.Greater: ">"`, `segment.Greater: ">="`},
	{"gte compares as gt", sqlFile, `segment.AtLeast: ">="`, `segment.AtLeast: ">"`},
	{"lt compares as lte", sqlFile, `segment.Less:    "<"`, `segment.Less:    "<="`},
	{"lte compares as lt", sqlFile, `segment.AtMost:  "<="`, `segment.AtMost:  "<"`},
	{"eq compares as gte", sqlFile, `segment.Equal:   "="`, `segment.Equal:   ">="`},

	// Groups, permission and counts.
	{"the rule for everyone selects nobody", sqlFile, `return "TRUE"`, `return "FALSE"`},
	{"an or group acts as and", sqlFile, `operator = " OR "`, `operator = " AND "`},
	{"people without a permission are counted", countFile, "\n\t\t      WHERE `+smsAllowed+` OR `+emailAllowed+`) AS reachable", ") AS reachable"},
	{"selected total counts only SMS", countFile, "count(*) FILTER (WHERE matched),", "count(*) FILTER (WHERE matched AND sms),"},
	{"selected channels swapped", countFile, "&c.Selected.SMS, &c.Selected.Email", "&c.Selected.Email, &c.Selected.SMS"},
	{"nobody reachable counts as everyone", countFile, "c.Reachable.Total > 0 && ", ""},
	{"Root returns the rule's own tree", ruleFile, "return clone(*r.root), true", "return *r.root, true"},

	// Limits and value checks.
	{"four levels allowed", validateFile, "maxLevels     = 3", "maxLevels     = 4"},
	{"21 conditions allowed", validateFile, "maxConditions = 20", "maxConditions = 21"},
	{"3651 days allowed", validateFile, "maxDays       = 3650", "maxDays       = 3651"},
	{"too many orders allowed", validateFile, "maxOrders     = 1_000_000", "maxOrders     = 1_000_001"},
	{"too large an amount allowed", validateFile, "maxKurus      = 10_000_000_000", "maxKurus      = 10_000_000_001"},
	{"1999 allowed", validateFile, "minYear       = 2000", "minYear       = 1999"},
	{"2101 allowed", validateFile, "maxYear       = 2100", "maxYear       = 2101"},
	{"0 days allowed", validateFile, "n >= 1 && n", "n >= 0 && n"},
	{"a repeated city allowed", validateFile, "seen[city] || ", ""},
	{"an empty city list allowed", validateFile, "len(cities) > 0", "true"},
	{"every field has a period", validateFile, "return f == OrderCount || f == TotalSpent || f == LargestOrder || f == CartCount", "return true"},
	{"total spending has no period", validateFile, "return f == OrderCount || f == TotalSpent", "return f == OrderCount"},
	{"unreal dates allowed", validateFile, " && calendar.Today(d.Start()) == d", ""},
	{"periods are not range checked", validateFile, " || c.LastDays != nil && !validDays(Number(*c.LastDays))", ""},

	// Description.
	{"described days are always 30", describeFile, "c.Value.(Number), did)", "30, did)"},
	{"described period is always 30", describeFile, `günde", *c.LastDays)`, `günde", 30)`},
	{"description ignores not in last days", describeFile, "if c.Operator == NotInLastDays {", "if false {"},
	{"yes and no described the other way", describeFile, "if c.Operator == Yes {", "if c.Operator == No {"},
	{"city in described as not_in", describeFile, "if op == NotIn {", "if op == In {"},
	{"before described as after", describeFile, "if c.Operator == OnOrBefore {", "if c.Operator == OnOrAfter {"},
	{"or described as and", describeFile, "g.Connective == Or", "g.Connective == And"},
	{"cents written wrong", describeFile, "kurus%100", "kurus%10"},
	{"cart described as purchase", describeFile, `lastDays(c, "sepete ürün ekledi", "sepete ürün eklemedi")`, `lastDays(c, "alışveriş yaptı", "alışveriş yapmadı")`},
}

// mutants returns every fault to plant.
func mutants() ([]mutant, error) {
	generated, err := operatorMutants()
	if err != nil {
		return nil, err
	}
	return slices.Concat(listed, listedDates, listedRules, listedFlat, listedClarify, listedMock, listedContent, listedEditing, listedWatching, listedProvider, listedSending, listedClock, listedClaude, monthMutants(), generated), nil
}
