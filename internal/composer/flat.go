// Package composer turns a brief into a segment rule with the help of an LLM. It
// knows neither HTTP nor SQL, so it cannot reach a person or a count.
package composer

import (
	"encoding/json"
	"fmt"

	"campaign-composer/internal/segment"
)

// Problem is what is wrong with one item of a flat list, named by the id the
// LLM gave it. Item is empty when the problem is the list itself.
type Problem struct {
	Item    string `json:"item"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// problems collects what is wrong with a list.
type problems []Problem

func (p *problems) add(item, code, format string, args ...any) {
	*p = append(*p, Problem{Item: item, Code: code, Message: fmt.Sprintf(format, args...)})
}

// ParseRule turns the input of propose_segment, a flat list of items that name
// their parents, into a rule. The tree it builds is not kept: the caller only
// ever sees the rule.
func ParseRule(input json.RawMessage) (segment.Rule, []Problem) {
	var found problems
	everyone, items := readList(input, &found)
	switch {
	case len(found) > 0:
	case everyone && len(items) > 0:
		found.add("", "items_with_everyone", "With everyone set to true the list must be empty.")
	case everyone:
		return segment.Everyone(), nil
	case len(items) == 0:
		found.add("", "empty_list", "The list is empty. Set everyone to true only if the brief targets everyone.")
	}
	if len(found) > 0 {
		return segment.Rule{}, found
	}

	root := checkTree(items, &found)
	if len(found) > 0 {
		return segment.Rule{}, found
	}
	ids := map[string]string{} // path in the tree to the id of the item
	rule, err := segment.New(build(root, nil, childrenOf(items), ids))
	if err != nil {
		for _, v := range err.(segment.Violations) {
			found.add(ids[fmt.Sprint(v.Path)], string(v.Code), "%s", v.Message)
		}
		return segment.Rule{}, found
	}
	return rule, nil
}

// checkTree reports what keeps the items from being one tree and returns its root.
func checkTree(items []listItem, found *problems) listItem {
	byID := map[string]listItem{}
	for _, it := range items {
		_, seen := byID[it.id]
		switch {
		case it.id == "":
			found.add("", "invalid_id", "Every item needs an id of its own.")
		case seen:
			found.add(it.id, "duplicate_id", "The id %q is used more than once.", it.id)
		}
		byID[it.id] = it
	}

	var root listItem
	roots := 0
	for _, it := range items {
		if it.parent == nil {
			roots++
			if roots > 1 {
				found.add(it.id, "several_roots", "Only one item may have no parent.")
				continue
			}
			root = it
			if !it.isGroup {
				found.add(it.id, "root_not_group", "The item without a parent must be a group.")
			}
			continue
		}
		parent, ok := byID[*it.parent]
		switch {
		case !ok:
			found.add(it.id, "missing_parent", "There is no item with the id %q.", *it.parent)
		case !parent.isGroup:
			found.add(it.id, "parent_not_group", "The parent %q is not a group.", *it.parent)
		}
	}
	if roots == 0 {
		found.add("", "no_root", "One group must have no parent.")
	}
	for _, it := range items {
		if inCycle(it, byID) {
			found.add(it.id, "cycle", "The parents of this item form a cycle.")
		}
	}
	return root
}

// inCycle reports whether following the parents of it never ends.
func inCycle(it listItem, byID map[string]listItem) bool {
	for range len(byID) + 1 {
		if it.parent == nil {
			return false
		}
		parent, ok := byID[*it.parent]
		if !ok {
			return false
		}
		it = parent
	}
	return true
}

// childrenOf groups the items by parent, in the order of the list.
func childrenOf(items []listItem) map[string][]listItem {
	children := map[string][]listItem{}
	for _, it := range items {
		if it.parent != nil {
			children[*it.parent] = append(children[*it.parent], it)
		}
	}
	return children
}

// build makes the group of it, noting which item stands at which path.
func build(it listItem, path []int, children map[string][]listItem, ids map[string]string) segment.Group {
	ids[fmt.Sprint(path)] = it.id
	g := segment.Group{Connective: it.connective}
	for i, child := range children[it.id] {
		childPath := append(path[:len(path):len(path)], i)
		if child.isGroup {
			g.Children = append(g.Children, build(child, childPath, children, ids))
			continue
		}
		ids[fmt.Sprint(childPath)] = child.id
		g.Children = append(g.Children, child.condition)
	}
	return g
}
