package db

// This file is the stored form of a segment rule: our own format with a version.
// A stored rule is read through segment.New, or as the explicit mark of everyone,
// so that a damaged one is an error and never a rule that selects everybody.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

const ruleVersion = 1

type storedRule struct {
	Version  int         `json:"version"`
	Everyone bool        `json:"everyone,omitempty"`
	Root     *storedNode `json:"root,omitempty"`
}

// storedNode is a group, which has a connective and children, or a condition.
type storedNode struct {
	Connective segment.Connective `json:"connective,omitempty"`
	Children   []*storedNode      `json:"children,omitempty"`

	Field    segment.Field    `json:"field,omitempty"`
	Operator segment.Operator `json:"operator,omitempty"`
	// At most one of these holds the value.
	Cities segment.Cities     `json:"cities,omitempty"`
	Number *segment.Number    `json:"number,omitempty"`
	Date   *calendar.Date     `json:"date,omitempty"`
	Range  *segment.DateRange `json:"range,omitempty"`

	LastDays *int               `json:"last_days,omitempty"`
	Dates    *segment.DateRange `json:"dates,omitempty"`
}

func encodeRule(rule segment.Rule) ([]byte, error) {
	root, ok := rule.Root()
	if !ok {
		return nil, errors.New("there is no rule")
	}
	stored := storedRule{Version: ruleVersion, Everyone: rule.IsEveryone()}
	if !stored.Everyone {
		stored.Root = encodeNode(root)
	}
	return json.Marshal(stored)
}

func encodeNode(node segment.Node) *storedNode {
	switch n := node.(type) {
	case segment.Group:
		group := &storedNode{Connective: n.Connective}
		for _, child := range n.Children {
			group.Children = append(group.Children, encodeNode(child))
		}
		return group
	case segment.Condition:
		c := &storedNode{Field: n.Field, Operator: n.Operator, LastDays: n.LastDays, Dates: n.Dates}
		switch v := n.Value.(type) {
		case segment.Cities:
			c.Cities = v
		case segment.Number:
			c.Number = &v
		case calendar.Date:
			c.Date = &v
		case segment.DateRange:
			c.Range = &v
		}
		return c
	}
	return nil
}

func decodeRule(data []byte) (segment.Rule, error) {
	var stored storedRule
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&stored); err != nil {
		return segment.Rule{}, err
	}
	if _, err := d.Token(); err != io.EOF {
		return segment.Rule{}, errors.New("something follows the rule")
	}
	switch {
	case stored.Version != ruleVersion:
		return segment.Rule{}, fmt.Errorf("unknown version %d", stored.Version)
	case stored.Everyone && stored.Root == nil:
		return segment.Everyone(), nil
	case stored.Everyone || stored.Root == nil:
		return segment.Rule{}, errors.New("a rule has either a root or everyone")
	}
	node, err := decodeNode(stored.Root)
	if err != nil {
		return segment.Rule{}, err
	}
	root, ok := node.(segment.Group)
	if !ok {
		return segment.Rule{}, errors.New("the root is not a group")
	}
	return segment.New(root)
}

func decodeNode(n *storedNode) (segment.Node, error) {
	if n == nil {
		return nil, errors.New("an empty node")
	}
	var values []segment.Value
	if n.Cities != nil {
		values = append(values, n.Cities)
	}
	if n.Number != nil {
		values = append(values, *n.Number)
	}
	if n.Date != nil {
		values = append(values, *n.Date)
	}
	if n.Range != nil {
		values = append(values, *n.Range)
	}
	isCondition := n.Field != "" || n.Operator != "" || len(values) > 0 || n.LastDays != nil || n.Dates != nil
	if n.Connective == "" {
		if n.Children != nil || len(values) > 1 {
			return nil, errors.New("a condition with children or two values")
		}
		c := segment.Condition{Field: n.Field, Operator: n.Operator, LastDays: n.LastDays, Dates: n.Dates}
		if len(values) == 1 {
			c.Value = values[0]
		}
		return c, nil
	}
	if isCondition {
		return nil, errors.New("a group with the keys of a condition")
	}
	group := segment.Group{Connective: n.Connective}
	for _, child := range n.Children {
		node, err := decodeNode(child)
		if err != nil {
			return nil, err
		}
		group.Children = append(group.Children, node)
	}
	return group, nil
}
