package segment

import (
	"fmt"
	"slices"
)

const (
	CodeEmptyGroup        Code = "empty_group"
	CodeUnknownConnective Code = "unknown_connective"
	CodeInvalidNode       Code = "invalid_node"
	CodeUnknownField      Code = "unknown_field"
	CodeInvalidOperator   Code = "invalid_operator"
)

var comparisons = []Operator{Greater, AtLeast, Less, AtMost, Equal}

// operators is the closed list of fields and what each of them allows.
var operators = map[Field][]Operator{
	City:                   {In, NotIn},
	CartAdded:              {InLastDays, NotInLastDays},
	Purchased:              {InLastDays, NotInLastDays},
	PurchasedAfterLastCart: {Yes, No},
	OrderCount:             comparisons,
	TotalSpent:             comparisons,
	Registered:             {OnOrAfter, OnOrBefore, InLastDays, NotInLastDays},
}

// validator collects every violation instead of stopping at the first.
type validator struct {
	violations Violations
}

func (v *validator) add(path []int, code Code, message string) {
	v.violations = append(v.violations, Violation{Path: slices.Clone(path), Code: code, Message: message})
}

func (v *validator) group(g Group, path []int) {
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
	allowed, known := operators[c.Field]
	if !known {
		v.add(path, CodeUnknownField, fmt.Sprintf("Bilinmeyen alan: %q.", c.Field))
		return
	}
	if !slices.Contains(allowed, c.Operator) {
		v.add(path, CodeInvalidOperator, fmt.Sprintf("%q alanı %q operatörünü almaz.", c.Field, c.Operator))
	}
}
