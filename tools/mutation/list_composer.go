package main

const (
	flatFile = "internal/composer/flat.go"
	itemFile = "internal/composer/item.go"
)

// listedFlat are the hand written faults of turning the flat list of the LLM
// into a rule, and of the texts that changed for it.
var listedFlat = []mutant{
	// The accepted ranges and the range of one day.
	{"a range of days one short", validateFile, `"1-%d gün", maxDays)`, `"1-%d gün", maxDays-1)`},
	{"orders named in the unit of carts", validateFile, `thousands(maxOrders) + " adet"`, `thousands(maxOrders) + " kez"`},
	{"carts named in the unit of orders", validateFile, `thousands(maxOrders) + " kez"`, `thousands(maxOrders) + " adet"`},
	{"the amount named in cents", validateFile, "thousands(maxKurus/100)", "thousands(maxKurus)"},
	{"the years named wrong", validateFile, "olamaz\", minYear, maxYear)", "olamaz\", minYear, minYear)"},
	{"the number of cities not named", validateFile, "len(person.Provinces))", "0)"},
	{"the range of the days of a total not named", validateFile, `value += "; dönem " + days`, `value += ""`},
	{"the range of the dates of a total not named", validateFile, `value += "; dönem tarihleri " + dates`, `value += ""`},
	{"one day described as a range", describeFile, "case *r.From == *r.To:", "case r.From == r.To:"},

	// A value under the wrong key, or a dropped key.
	{"a key that does not belong is dropped", itemFile, "case !slices.Contains(period, key):", "case false:"},
	{"a group takes the keys of a condition", itemFile, `append([]string{"field", "operator"}, valueKeys...)`, `[]string{}`},
	{"an unknown key is dropped", itemFile, "!slices.Contains(known, key) {", "!slices.Contains(known, key) && false {"},
	{"a repeated key is dropped", itemFile, "if keys[key] {", "if false {"},
	{"a missing value is accepted", itemFile, "if len(value) > 0 && !given {", "if false && !given {"},
	{"an order count is read from the days", itemFile, `n, _ := integer("number")`, `n, _ := integer("last_days")`},
	{"spending is taken from number", itemFile, `return []string{"amount_tl"}, period, true`, `return []string{"number"}, period, true`},
	{"a period by days is dropped", itemFile, "c.LastDays = &days", "_ = days"},
	{"a period by dates is dropped", itemFile, "c.Dates = &segment.DateRange{From: from, To: to}", "c.Dates = nil"},

	// Lira.
	{"lira are taken as cents", itemFile, `(string(parts[2]) + "00")[:2]`, `string(parts[2])`},
	{"one decimal means one cent", itemFile, `(string(parts[2]) + "00")[:2]`, `("00" + string(parts[2]))[len(parts[2]):]`},
	{"three decimals allowed", itemFile, `([0-9]{1,2}))?$`, `([0-9]{1,3}))?$`},

	// The tree.
	{"a cycle is accepted", flatFile, "if inCycle(it, byID) {", "if false && inCycle(it, byID) {"},
	{"a missing parent is taken for a group", flatFile, "case !ok:", "case !ok && false:"},
	{"a condition may be a parent", flatFile, "case !parent.isGroup:", "case !parent.isGroup && false:"},
	{"several roots are accepted", flatFile, "if roots > 1 {", "if false {"},
	{"a condition may be the root", flatFile, "if !it.isGroup {", "if false {"},
	{"an id may repeat", flatFile, "case seen:", "case false && seen:"},
	{"everyone may have items", flatFile, "case everyone && len(items) > 0:", "case false:"},
	{"an empty list is everyone", flatFile, "case len(items) == 0:\n", "case len(items) == 0:\n\t\treturn segment.Everyone(), nil\n"},
	{"a violation names the group", flatFile, "ids[fmt.Sprint(childPath)] = child.id", "ids[fmt.Sprint(childPath)] = it.id"},
}
