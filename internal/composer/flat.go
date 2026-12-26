// Package composer turns a brief into a segment rule with the help of an LLM. It
// knows neither HTTP nor SQL, so it cannot reach a person or a count.
package composer

import (
	"encoding/json"

	"campaign-composer/internal/segment"
)

// Problem is what is wrong with one item of a flat list, named by the id the
// LLM gave it. Item is empty when the problem is the list itself.
type Problem struct {
	Item    string `json:"item"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ParseRule turns the input of propose_segment, a flat list of items that name
// their parents, into a rule.
func ParseRule(input json.RawMessage) (segment.Rule, []Problem) {
	return segment.Rule{}, nil
}
