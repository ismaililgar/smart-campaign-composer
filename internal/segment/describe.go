package segment

import (
	"fmt"
	"strconv"
	"strings"

	"campaign-composer/internal/calendar"
)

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
	if r.IsEveryone() {
		return Description{Text: "Herkes"}
	}
	return describeGroup(*r.root)
}

func describeGroup(g Group) Description {
	d := Description{Text: "Tümü sağlanmalı"}
	if g.Connective == Or {
		d.Text = "En az biri sağlanmalı"
	}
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
	case CartAdded:
		switch c.Operator {
		case InDates, NotInDates:
			return inDates(c, "sepete ürün ekledi", "sepete ürün eklemedi")
		case Ever:
			return "Daha önce sepete ürün ekledi"
		case Never:
			return "Sepete hiç ürün eklemedi"
		}
		return lastDays(c, "sepete ürün ekledi", "sepete ürün eklemedi")
	case Purchased:
		if c.Operator == InDates || c.Operator == NotInDates {
			return inDates(c, "alışveriş yaptı", "alışveriş yapmadı")
		}
		return lastDays(c, "alışveriş yaptı", "alışveriş yapmadı")
	case PurchasedAfterLastCart:
		if c.Operator == Yes {
			return "Son sepete eklemesinden sonra alışveriş yaptı"
		}
		return "Sepete ürün ekledi ama son eklemesinden sonra alışveriş yapmadı"
	case OrderCount:
		return totalSentence(c, "sipariş sayısı", thousands(c.Value.(Number)), "adet", "adetten")
	case TotalSpent:
		return totalSentence(c, "harcama", lira(c.Value.(Number)), "TL", "TL'den")
	case LargestOrder:
		return totalSentence(c, "en yüksek tek sipariş", lira(c.Value.(Number)), "TL", "TL'den")
	case CartCount:
		return totalSentence(c, "sepete ekleme sayısı", thousands(c.Value.(Number)), "kez", "kezden")
	case Registered:
		return registrationSentence(c)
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

// lastDays describes a "did or did not in the last N days" condition.
func lastDays(c Condition, did, didNot string) string {
	if c.Operator == NotInLastDays {
		did = didNot
	}
	return fmt.Sprintf("Son %d günde %s", c.Value.(Number), did)
}

// totalSentence describes a comparison with a total over the orders. counted is
// the unit after the amount, ablative the same unit before "fazla" and "az".
func totalSentence(c Condition, name, amount, counted, ablative string) string {
	period := "Tüm zamanlarda"
	switch {
	case c.LastDays != nil:
		period = fmt.Sprintf("Son %d günde", *c.LastDays)
	case c.Dates != nil:
		period = rangePhrase(*c.Dates)
	}
	var comparison string
	switch c.Operator {
	case Greater:
		comparison = amount + " " + ablative + " fazla"
	case AtLeast:
		comparison = "en az " + amount + " " + counted
	case Less:
		comparison = amount + " " + ablative + " az"
	case AtMost:
		comparison = "en fazla " + amount + " " + counted
	case Equal:
		comparison = "tam " + amount + " " + counted
	}
	return period + " " + name + ": " + comparison
}

// thousands writes a non-negative number with Turkish thousands separators.
func thousands(n Number) string {
	s := strconv.FormatInt(int64(n), 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s
}

// lira writes an amount given in cents.
func lira(kurus Number) string {
	return fmt.Sprintf("%s,%02d", thousands(kurus/100), kurus%100)
}

var months = [...]string{"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran",
	"Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"}

func registrationSentence(c Condition) string {
	day, exact := c.Value.(calendar.Date)
	if !exact {
		return lastDays(c, "kayıt oldu", "kayıt olmadı")
	}
	side := "sonrası"
	if c.Operator == OnOrBefore {
		side = "öncesi"
	}
	return fmt.Sprintf("Kayıt tarihi: %s veya %s", dayName(day), side)
}

// dayName writes a day as in "1 Kasım 2025".
func dayName(d calendar.Date) string {
	return fmt.Sprintf("%d %s %d", d.Day, months[d.Month-1], d.Year)
}

// rangePhrase says when something happened within a date range.
func rangePhrase(r DateRange) string {
	switch {
	case r.To == nil:
		return dayName(*r.From) + " veya sonrasında"
	case r.From == nil:
		return dayName(*r.To) + " veya öncesinde"
	case *r.From == *r.To:
		return dayName(*r.From) + " tarihinde"
	}
	return dayName(*r.From) + " - " + dayName(*r.To) + " arasında"
}

// inDates describes a "did or did not in a date range" condition.
func inDates(c Condition, did, didNot string) string {
	if c.Operator == NotInDates {
		did = didNot
	}
	return rangePhrase(c.Value.(DateRange)) + " " + did
}
