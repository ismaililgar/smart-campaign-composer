package db_test

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"campaign-composer/internal/db"
	"campaign-composer/internal/person"
	"campaign-composer/internal/seed"
	"campaign-composer/internal/segment"
)

func (g *generator) condition() segment.Condition {
	c := allPairs[g.rng.IntN(len(allPairs))]
	g.left--
	g.seen[fmt.Sprint(c.Field, " ", c.Operator)] = true
	switch {
	case c.Field == segment.City:
		// A big city, so that somebody matches, and up to two others.
		cities := segment.Cities{[]string{"İstanbul", "Ankara", "İzmir"}[g.rng.IntN(3)]}
		for _, i := range g.rng.Perm(len(person.Provinces))[:g.rng.IntN(3)] {
			if person.Provinces[i] != cities[0] {
				cities = append(cities, person.Provinces[i])
			}
		}
		c.Value = cities
	case c.Operator == segment.InDates || c.Operator == segment.NotInDates:
		c.Value = g.dates()
	case c.Operator == segment.InLastDays || c.Operator == segment.NotInLastDays:
		c.Value = segment.Number(g.days())
	case c.Operator == segment.OnOrAfter || c.Operator == segment.OnOrBefore:
		c.Value = g.date()
	case c.Field == segment.TotalSpent || c.Field == segment.LargestOrder:
		c.Value = g.amount()
	case c.Field == segment.OrderCount || c.Field == segment.CartCount:
		c.Value = segment.Number(g.rng.IntN(6))
	}
	switch c.Field {
	case segment.OrderCount, segment.TotalSpent, segment.LargestOrder, segment.CartCount:
		kind := []string{"all time", "last days", "dates"}[g.rng.IntN(3)]
		g.seen[fmt.Sprint(c.Field, " ", kind)] = true
		if kind == "last days" {
			days := g.days()
			c.LastDays = &days
		} else if kind == "dates" {
			dates := g.dates()
			c.Dates = &dates
		}
	}
	return c
}

// group makes a group at level 1 to 3 with up to three children.
func (g *generator) group(level int) segment.Group {
	group := segment.Group{Connective: []segment.Connective{segment.And, segment.Or}[g.rng.IntN(2)]}
	for range 1 + g.rng.IntN(3) {
		switch {
		case g.left == 0:
		case level < 3 && g.rng.IntN(4) == 0:
			group.Children = append(group.Children, g.group(level+1))
		default:
			group.Children = append(group.Children, g.condition())
		}
	}
	if len(group.Children) == 0 {
		group.Children = []segment.Node{g.condition()}
	}
	return group
}

// readable writes a rule the way it is shown, one line per condition.
func readable(d segment.Description, indent int) string {
	text := strings.Repeat("  ", indent) + d.Text + "\n"
	for _, child := range d.Children {
		text += readable(child, indent+1)
	}
	return text
}

// Test 54: the SQL selects the same people as the rules mean.
func TestCompareRandomRulesWithTheReference(t *testing.T) {
	people := seed.Generate(refDay)[:500]
	customers := make([]customer, len(people))
	for i, p := range people {
		c := customer{city: p.City, noSMS: !p.SMSPermission, noEmail: !p.EmailPermission,
			registered: p.RegisteredAt, carts: p.CartAdditions}
		for _, o := range p.Orders {
			c.orders = append(c.orders, order{o.OrderedAt, o.TotalKurus})
		}
		customers[i] = c
	}
	f := newFixture(t, customers...)

	g := &generator{rng: rand.New(rand.NewPCG(54, 1)), people: people, seen: map[string]bool{}}
	const rules = 200
	partial := 0
	for i := range rules {
		g.left = 20
		root := g.group(1)
		rule, err := segment.New(root)
		if err != nil {
			t.Fatalf("rule %d: %v %+v", i, err, err)
		}
		var want db.RecipientCounts
		add := func(c *db.ChannelCounts, p seed.Person) {
			if p.SMSPermission {
				c.SMS++
			}
			if p.EmailPermission {
				c.Email++
			}
			c.Total++
		}
		for _, p := range people {
			if !p.SMSPermission && !p.EmailPermission {
				continue
			}
			add(&want.Reachable, p)
			if meant(root, p) {
				add(&want.Selected, p)
			}
		}
		want.Everyone = want.Selected.Total == want.Reachable.Total && want.Reachable.Total > 0
		if want.Selected.Total > 0 && want.Selected.Total < want.Reachable.Total {
			partial++
		}
		if got := f.count(t, rule); got != want {
			t.Errorf("rule %d:\n%sgot  %+v\nwant %+v", i, readable(rule.Describe(), 0), got, want)
		}
	}

	for _, pair := range allPairs {
		if key := fmt.Sprint(pair.Field, " ", pair.Operator); !g.seen[key] {
			t.Errorf("never tried: %s", key)
		}
	}
	for _, field := range []segment.Field{segment.OrderCount, segment.TotalSpent, segment.LargestOrder, segment.CartCount} {
		for _, kind := range []string{"all time", "last days", "dates"} {
			if !g.seen[fmt.Sprint(field, " ", kind)] {
				t.Errorf("never tried: %s %s", field, kind)
			}
		}
	}
	// Rules that select everyone or nobody cannot tell much apart.
	t.Logf("%d of %d rules select some but not all", partial, rules)
	if partial < rules/4 {
		t.Errorf("only %d of %d rules select some but not all", partial, rules)
	}
}
