package segment

import (
	"fmt"
	"slices"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/person"
)

const (
	CodeEmptyGroup        Code = "empty_group"
	CodeUnknownConnective Code = "unknown_connective"
	CodeInvalidNode       Code = "invalid_node"
	CodeUnknownField      Code = "unknown_field"
	CodeInvalidOperator   Code = "invalid_operator"
	CodeInvalidValue      Code = "invalid_value"
	CodeUnexpectedPeriod  Code = "unexpected_period"
	CodeConflictingPeriod Code = "conflicting_periods"
	CodeTooDeep           Code = "too_deep"
	CodeTooManyConditions Code = "too_many_conditions"
)

// Limits of the values a rule may hold.
const (
	maxLevels     = 3 // nested groups, the root being the first
	maxConditions = 20
	maxDays       = 3650
	maxOrders     = 1_000_000
	maxKurus      = 10_000_000_000 // 100 million TL
	minYear       = 2000
	maxYear       = 2100
)

var comparisons = []Operator{Greater, AtLeast, Less, AtMost, Equal}

// operators is the closed list of fields and what each of them allows.
var operators = map[Field][]Operator{
	City:                   {In, NotIn},
	CartAdded:              {InLastDays, NotInLastDays, Ever, Never, InDates, NotInDates},
	Purchased:              {InLastDays, NotInLastDays, InDates, NotInDates},
	PurchasedAfterLastCart: {Yes, No},
	OrderCount:             comparisons,
	TotalSpent:             comparisons,
	LargestOrder:           comparisons,
	CartCount:              comparisons,
	Registered:             {OnOrAfter, OnOrBefore, InLastDays, NotInLastDays},
}

// validator collects every violation instead of stopping at the first.
type validator struct {
	violations Violations
	conditions int
}

func (v *validator) add(path []int, code Code, message string) {
	v.violations = append(v.violations, Violation{Path: slices.Clone(path), Code: code, Message: message})
}

func (v *validator) group(g Group, path []int) {
	if len(path) >= maxLevels {
		v.add(path, CodeTooDeep, fmt.Sprintf("En fazla %d grup iç içe olabilir.", maxLevels))
		return
	}
	if g.Connective != And && g.Connective != Or {
		v.add(path, CodeUnknownConnective, fmt.Sprintf("Bilinmeyen bağlaç: %q.", g.Connective))
	}
	if len(g.Children) == 0 {
		v.add(path, CodeEmptyGroup, "Grup boş olamaz.")
	}
	for i, child := range g.Children {
		childPath := append(slices.Clip(path), i)
		switch n := child.(type) {
		case Group:
			v.group(n, childPath)
		case Condition:
			v.condition(n, childPath)
		default:
			v.add(childPath, CodeInvalidNode, "Öğe bir grup veya koşul olmalı.")
		}
	}
}

func (v *validator) condition(c Condition, path []int) {
	v.conditions++
	if v.conditions == maxConditions+1 {
		v.add(path, CodeTooManyConditions, fmt.Sprintf("En fazla %d koşul olabilir.", maxConditions))
	}
	allowed, known := operators[c.Field]
	if !known {
		v.add(path, CodeUnknownField, fmt.Sprintf("Bilinmeyen alan: %q.", c.Field))
		return
	}
	if !slices.Contains(allowed, c.Operator) {
		v.add(path, CodeInvalidOperator, fmt.Sprintf("%q alanı %q operatörünü almaz.", c.Field, c.Operator))
		return
	}
	if !validValue(c) || c.LastDays != nil && !validDays(Number(*c.LastDays)) || c.Dates != nil && !validRange(*c.Dates) {
		v.add(path, CodeInvalidValue, fmt.Sprintf("%q alanı için değer geçersiz. Kabul edilen: %s.", c.Field, accepted(c)))
	}
	switch {
	case (c.LastDays != nil || c.Dates != nil) && !hasPeriod(c.Field):
		v.add(path, CodeUnexpectedPeriod, fmt.Sprintf("%q alanı dönem almaz.", c.Field))
	case c.LastDays != nil && c.Dates != nil:
		v.add(path, CodeConflictingPeriod, "Son N gün ve tarih aralığı birlikte verilemez.")
	}
}

// accepted names the ranges of everything the condition holds. The corrector of
// an invalid rule reads it.
func accepted(c Condition) string {
	days := fmt.Sprintf("1-%d gün", maxDays)
	dates := fmt.Sprintf("%d-%d yıllarında gerçek bir gün, ilk gün son günden sonra olamaz", minYear, maxYear)
	var value string
	switch {
	case c.Operator == Never, c.Operator == Ever, c.Field == PurchasedAfterLastCart:
		value = "değer verilmez"
	case c.Field == City:
		value = fmt.Sprintf("%d il adından en az biri, her biri bir kez", len(person.Provinces))
	case c.Operator == InDates, c.Operator == NotInDates, c.Operator == OnOrAfter, c.Operator == OnOrBefore:
		value = dates
	case c.Field == OrderCount:
		value = "0-" + thousands(maxOrders) + " adet"
	case c.Field == CartCount:
		value = "0-" + thousands(maxOrders) + " kez"
	case c.Field == LargestOrder, c.Field == TotalSpent:
		value = "0-" + thousands(maxKurus/100) + " TL"
	default:
		value = days
	}
	if c.LastDays != nil {
		value += "; dönem " + days
	}
	if c.Dates != nil {
		value += "; dönem tarihleri " + dates
	}
	return value
}

// validValue reports whether the value fits the field and the operator, which
// are already known to fit each other.
func validValue(c Condition) bool {
	switch {
	case c.Field == PurchasedAfterLastCart, c.Operator == Ever, c.Operator == Never:
		return c.Value == nil
	case c.Field == City:
		cities, ok := c.Value.(Cities)
		return ok && validCities(cities)
	case c.Operator == InDates || c.Operator == NotInDates:
		r, ok := c.Value.(DateRange)
		return ok && validRange(r)
	case c.Operator == OnOrAfter || c.Operator == OnOrBefore:
		day, ok := c.Value.(calendar.Date)
		return ok && validDate(day)
	}
	n, ok := c.Value.(Number)
	switch {
	case !ok:
		return false
	case c.Field == OrderCount, c.Field == CartCount:
		return n >= 0 && n <= maxOrders
	case c.Field == TotalSpent, c.Field == LargestOrder:
		return n >= 0 && n <= maxKurus
	}
	return validDays(n)
}

func validDays(n Number) bool {
	return n >= 1 && n <= maxDays
}

// validCities reports whether cities names at least one province, each once and
// spelled as in the list.
func validCities(cities Cities) bool {
	seen := map[string]bool{}
	for _, city := range cities {
		if seen[city] || !slices.Contains(person.Provinces, city) {
			return false
		}
		seen[city] = true
	}
	return len(cities) > 0
}

// validDate reports whether d is a day that exists, in the accepted years.
func validDate(d calendar.Date) bool {
	// time.Date rolls 30 February over to March, so a real day survives the trip.
	return d.Year >= minYear && d.Year <= maxYear && calendar.Today(d.Start()) == d
}

// validRange reports whether r has at least one end, only real ends and, with
// both, a first day that is not after the last.
func validRange(r DateRange) bool {
	for _, end := range []*calendar.Date{r.From, r.To} {
		if end != nil && !validDate(*end) {
			return false
		}
	}
	if r.From != nil && r.To != nil {
		return !r.From.Start().After(r.To.Start())
	}
	return r.From != nil || r.To != nil
}

// hasPeriod reports whether the field can be limited to recent orders.
func hasPeriod(f Field) bool {
	return f == OrderCount || f == TotalSpent || f == LargestOrder || f == CartCount
}
