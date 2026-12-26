package main

// listedRules are the hand written faults of validating, copying and describing
// date ranges, the largest order and the cart count.
var listedRules = []mutant{
	// Validation.
	{"both periods allowed", validateFile, "case c.LastDays != nil && c.Dates != nil:", "case false:"},
	{"a date period is not checked", validateFile, " || c.Dates != nil && !validRange(*c.Dates)", ""},
	{"a date range value is not checked", validateFile, "return ok && validRange(r)", "return ok && (validRange(r) || true)"},
	{"a reversed range allowed", validateFile, "return !r.From.Start().After(r.To.Start())", "return true"},
	{"an empty range allowed", validateFile, "return r.From != nil || r.To != nil", "return true"},
	{"an unreal range end allowed", validateFile, "end != nil && !validDate(*end)", "end != nil && !validDate(*end) && false"},
	{"a date period allowed on any field", validateFile, "(c.LastDays != nil || c.Dates != nil) && !hasPeriod", "c.LastDays != nil && !hasPeriod"},
	{"the largest order has no period", validateFile, " || f == LargestOrder", ""},
	{"the cart count has no period", validateFile, " || f == CartCount", ""},
	{"the largest order has the limit of days", validateFile, ", c.Field == LargestOrder:", ":"},
	{"the cart count has the limit of days", validateFile, ", c.Field == CartCount:", ":"},

	// Copying.
	{"the city list is shared", ruleFile, "n.Value = slices.Clone(value)", "n.Value = slices.Clip(value)"},
	{"the date range value is shared", ruleFile, "n.Value = cloneRange(value)", "n.Value = value"},
	{"the number of days is shared", ruleFile, "n.LastDays = &days", "_ = days"},
	{"the date period is shared", ruleFile, "n.Dates = &dates", "_ = dates"},
	{"the ends of a range are shared", ruleFile, "return DateRange{From: cloneDate(r.From), To: cloneDate(r.To)}", "return r"},
	{"the first day of a range is shared", ruleFile, "From: cloneDate(r.From)", "From: r.From"},
	{"the last day of a range is shared", ruleFile, "To: cloneDate(r.To)", "To: r.To"},
	{"the children of the root are shared", ruleFile, "g.Children = children", "_ = children"},
	{"the children of a nested group are shared", ruleFile, "children[i] = clone(n)", "children[i] = n"},
	{"a pointer added to a condition is not copied", ruleFile, "\tDates    *DateRange\n}", "\tDates    *DateRange\n\tExtra    *int\n}"},

	// Description.
	{"a range is described backwards", describeFile, `dayName(*r.From) + " - " + dayName(*r.To)`, `dayName(*r.To) + " - " + dayName(*r.From)`},
	{"since described as until", describeFile, `dayName(*r.From) + " veya sonrasında"`, `dayName(*r.From) + " veya öncesinde"`},
	{"until described as since", describeFile, `dayName(*r.To) + " veya öncesinde"`, `dayName(*r.To) + " veya sonrasında"`},
	{"description ignores not_in_dates", describeFile, "if c.Operator == NotInDates {", "if false {"},
	{"a date period described as all time", describeFile, "period = rangePhrase(*c.Dates)", `period = "Tüm zamanlarda"`},
	{"the largest order described as spending", describeFile, `"en yüksek tek sipariş"`, `"harcama"`},
	{"the cart count in the unit of orders", describeFile, `"kez", "kezden"`, `"adet", "adetten"`},
}
