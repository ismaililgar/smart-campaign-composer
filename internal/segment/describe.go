package segment

import "strings"

// Description is a rule in Turkish, shaped like the rule.
type Description struct {
	Text     string
	Children []Description
}

// Describe returns the rule as readable Turkish conditions.
func (r Rule) Describe() Description {
	if r.root == nil {
		return Description{}
	}
	return describeGroup(*r.root)
}

func describeGroup(g Group) Description {
	var d Description
	for _, child := range g.Children {
		switch n := child.(type) {
		case Group:
			d.Children = append(d.Children, describeGroup(n))
		case Condition:
			d.Children = append(d.Children, Description{Text: sentence(n)})
		}
	}
	return d
}

// sentence describes a validated condition.
func sentence(c Condition) string {
	switch c.Field {
	case City:
		return citySentence(c.Operator, c.Value.(Cities))
	}
	return ""
}

func citySentence(op Operator, cities Cities) string {
	if op == NotIn {
		return "Şehir şunlardan biri değil: " + strings.Join(cities, ", ")
	}
	last := len(cities) - 1
	if last == 0 {
		return "Şehir: " + cities[0]
	}
	return "Şehir: " + strings.Join(cities[:last], ", ") + " veya " + cities[last]
}
