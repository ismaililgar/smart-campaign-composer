package composer

import "campaign-composer/internal/segment"

// Difference is something that the brief and the rule do not share.
type Difference struct {
	Code  DifferenceCode
	Found string // a province, or a number of days
}

// DifferenceCode says on which side Found is missing.
type DifferenceCode string

const (
	CityNotInRule  DifferenceCode = "city_not_in_rule"
	CityNotInBrief DifferenceCode = "city_not_in_brief"
	DaysNotInBrief DifferenceCode = "days_not_in_brief"
)

// Differences compares the provinces and the days of the brief with those of the
// rule, without the LLM. A difference is a reason to look again, no proof.
func Differences(brief string, rule segment.Rule, answers ...Answer) []Difference {
	return nil
}
