package segment

import (
	"fmt"
	"slices"
)

const (
	CodeEmptyGroup        Code = "empty_group"
	CodeUnknownConnective Code = "unknown_connective"
	CodeInvalidNode       Code = "invalid_node"
)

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
		default:
			v.add(childPath, CodeInvalidNode, "Öğe bir grup veya koşul olmalı.")
		}
	}
}
