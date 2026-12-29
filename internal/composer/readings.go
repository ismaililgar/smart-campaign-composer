package composer

// This file finds a rule that takes one of two readings of "added to the cart but
// did not buy": no order in the same period, or none after the last cart
// addition. Only the marketer knows which is meant.

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// askReading goes back to the LLM with such a rule.
const askReading = "Not taken yet. The brief does not say whether \"did not buy\" means no order in the same period as the " +
	"cart addition or no order after the last cart addition; these are different people, and only the marketer knows. " +
	"Ask with " + AskClarification + ", kind meaning, with both as options. Only if the words of the brief rule one of them " +
	"out, propose the rule again."

var (
	// afterwards are the beginnings of words that may place "did not buy" after the
	// cart addition, didNot the words that say it.
	afterwards = regexp.MustCompile(`^(?:sonra|beri|ardindan|yana)`)
	didNot     = regexp.MustCompile(`m[ae](?:y[ae]n|m[iu]s|z)|^hic|^yok`)
)

// saysAfter reports whether text places "did not buy" after something: "sonra
// almayanlar", or an answer that ends with "sonra". "Bayramdan sonra gönder" does
// not.
func saysAfter(text string) bool {
	all := words.FindAllString(plainLetters(text), -1)
	for i, word := range all {
		if !afterwards.MatchString(word) {
			continue
		}
		next := all[i+1 : min(i+5, len(all))]
		if len(next) == 0 || slices.ContainsFunc(next, didNot.MatchString) {
			return true
		}
	}
	return false
}

// readings returns the readings that rule takes and known, the brief with the
// answers, does not settle.
func readings(known string, rule segment.Rule) []Difference {
	root, ok := rule.Root()
	if !ok {
		return nil
	}
	var carts, orders []period
	after := false
	conditionsOf(root, func(c segment.Condition) {
		p, dated := periodOf(c)
		switch {
		case c.Field == segment.PurchasedAfterLastCart && c.Operator == segment.No:
			after = true
		case !dated:
		case c.Operator == segment.InLastDays && c.Field == segment.CartAdded,
			c.Operator == segment.InDates && c.Field == segment.CartAdded,
			c.Field == segment.CartCount && !isNone(c):
			carts = append(carts, p)
		case c.Operator == segment.NotInLastDays && c.Field == segment.Purchased,
			c.Operator == segment.NotInDates && c.Field == segment.Purchased,
			c.Field == segment.OrderCount && isNone(c):
			orders = append(orders, p)
		}
	})
	var all []Difference
	if slices.ContainsFunc(orders, func(p period) bool { return slices.Contains(carts, p) && p.named(known) < 2 }) {
		all = append(all, Difference{Code: PeriodShared})
	}
	if after && !saysAfter(known) {
		all = append(all, Difference{Code: AfterLastCart})
	}
	return all
}

func conditionsOf(g segment.Group, visit func(segment.Condition)) {
	for _, child := range g.Children {
		switch n := child.(type) {
		case segment.Group:
			conditionsOf(n, visit)
		case segment.Condition:
			visit(n)
		}
	}
}

// isNone reports whether a number of orders or cart additions has to be 0.
func isNone(c segment.Condition) bool {
	n, _ := c.Value.(segment.Number)
	return n == 0 && (c.Operator == segment.Equal || c.Operator == segment.AtMost) || n == 1 && c.Operator == segment.Less
}

// period is the last days or the dates of a condition. An end that is open is zero.
type period struct {
	days     int
	from, to calendar.Date
}

func periodOf(c segment.Condition) (period, bool) {
	dates := func(r segment.DateRange) (p period, ok bool) {
		if r.From != nil {
			p.from = *r.From
		}
		if r.To != nil {
			p.to = *r.To
		}
		return p, true
	}
	switch {
	case c.LastDays != nil:
		return period{days: *c.LastDays}, true
	case c.Dates != nil:
		return dates(*c.Dates)
	}
	switch v := c.Value.(type) {
	case segment.DateRange:
		return dates(v)
	case segment.Number:
		return period{days: int(v)}, c.Operator == segment.InLastDays || c.Operator == segment.NotInLastDays
	}
	return period{}, false
}

var monthNames = []string{"ocak", "subat", "mart", "nisan", "mayis", "haziran", "temmuz", "agustos", "eylul", "ekim", "kasim", "aralik"}

// named counts how often text names p as a time behind us. Dates count by their first day, or by its
// month if the text has no such day.
func (p period) named(text string) (times int) {
	if p.days > 0 {
		for _, s := range periodsOf(text) {
			if s.past && s.from <= p.days && p.days <= s.to {
				times++
			}
		}
		return times
	}
	first := p.from
	if first == (calendar.Date{}) {
		first = p.to
	}
	all := append(words.FindAllString(plainLetters(text), -1), "")
	months := 0
	for i, word := range all {
		number, _, _ := strings.Cut(word, "'")
		n, err := strconv.Atoi(number)
		// "%15" and "15 TL" are no days.
		isAmount := i > 0 && (all[i-1] == "%" || all[i-1] == "yuzde") || err == nil && slices.Contains([]string{"%", "tl", "lira", "₺"}, all[i+1])
		switch {
		case err == nil && n == first.Day && !isAmount:
			times++
		case strings.HasPrefix(word, monthNames[first.Month-1]):
			months++
		}
	}
	if times == 0 {
		return months
	}
	return times
}
