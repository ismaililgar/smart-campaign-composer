package composer

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// listItem is one item of a flat list, read and checked on its own.
type listItem struct {
	id         string
	parent     *string
	isGroup    bool
	connective segment.Connective
	condition  segment.Condition
}

// valueKeys are the keys an item can hold a value in.
var valueKeys = []string{"cities", "number", "amount_tl", "date", "from", "to", "last_days"}

// readList reads the list strictly: nothing in it is silently left out.
func readList(input json.RawMessage, found *problems) (everyone bool, items []listItem) {
	var list map[string]json.RawMessage
	var raw []map[string]json.RawMessage
	err := oneValue(input)
	if err == nil {
		err = json.Unmarshal(input, &list)
	}
	for key, value := range list {
		switch {
		case err != nil:
		case key == "everyone":
			err = json.Unmarshal(value, &everyone)
		case key == "items":
			err = json.Unmarshal(value, &raw)
		default:
			err = errors.New("unknown key " + strconv.Quote(key))
		}
	}
	known := append([]string{"id", "parent", "connective", "field", "operator"}, valueKeys...)
	for _, keys := range raw {
		for key := range keys {
			if err == nil && !slices.Contains(known, key) {
				err = errors.New("unknown key " + strconv.Quote(key))
			}
		}
	}
	if err != nil || list == nil {
		found.add("", "invalid_input", "The input does not fit the schema: %v.", err)
		return false, nil
	}
	for _, keys := range raw {
		items = append(items, readItem(keys, found))
	}
	return everyone, items
}

// oneValue reports an error unless input is one JSON value in which no object
// repeats a key: the decoder would keep only the last one.
func oneValue(input []byte) error {
	d := json.NewDecoder(bytes.NewReader(input))
	d.UseNumber()
	var walk func() error
	walk = func() error {
		token, err := d.Token()
		if err != nil {
			return err
		}
		if token != json.Delim('{') && token != json.Delim('[') {
			return nil
		}
		keys := map[any]bool{}
		for d.More() {
			if token == json.Delim('{') {
				key, err := d.Token()
				if err != nil {
					return err
				}
				if keys[key] {
					return errors.New("a key is repeated")
				}
				keys[key] = true
			}
			if err := walk(); err != nil {
				return err
			}
		}
		_, err = d.Token()
		return err
	}
	if err := walk(); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("something follows the value")
	}
	return nil
}

// readItem reads one item. A key that is null is the same as one left out.
func readItem(keys map[string]json.RawMessage, found *problems) listItem {
	for key, value := range keys {
		if string(value) == "null" {
			delete(keys, key)
		}
	}
	var it listItem
	text := func(key string) (s string) {
		if value, ok := keys[key]; ok && json.Unmarshal(value, &s) != nil {
			found.add(it.id, "invalid_value", "%s must be a string.", key)
		}
		return s
	}
	it.id = text("id")
	if _, ok := keys["parent"]; ok {
		parent := text("parent")
		it.parent = &parent
	}
	connective, field, operator := text("connective"), text("field"), text("operator")
	_, it.isGroup = keys["connective"]
	switch {
	case it.isGroup:
		it.connective = segment.Connective(connective)
		for _, key := range append([]string{"field", "operator"}, valueKeys...) {
			if _, ok := keys[key]; ok {
				found.add(it.id, "unexpected_key", "A group does not take %s.", key)
			}
		}
	case keys["field"] == nil && keys["operator"] == nil:
		found.add(it.id, "invalid_item", "An item is a group with a connective or a condition with a field.")
	default:
		it.condition = readCondition(it.id, segment.Field(field), segment.Operator(operator), keys, found)
	}
	return it
}

// valueOf returns the keys that hold the value of a field with an operator, one
// of which must be there, and those of its optional period. known is false for a
// pair that does not exist, which segment.New reports.
func valueOf(f segment.Field, op segment.Operator) (value, period []string, known bool) {
	switch op {
	case segment.InLastDays, segment.NotInLastDays:
		return []string{"last_days"}, nil,
			f == segment.CartAdded || f == segment.Purchased || f == segment.Registered
	case segment.InDates, segment.NotInDates:
		return []string{"from", "to"}, nil, f == segment.CartAdded || f == segment.Purchased
	case segment.OnOrAfter, segment.OnOrBefore:
		return []string{"date"}, nil, f == segment.Registered
	case segment.Ever, segment.Never:
		return nil, nil, f == segment.CartAdded
	case segment.Yes, segment.No:
		return nil, nil, f == segment.PurchasedAfterLastCart
	case segment.In, segment.NotIn:
		return []string{"cities"}, nil, f == segment.City
	case segment.Greater, segment.AtLeast, segment.Less, segment.AtMost, segment.Equal:
		period = []string{"last_days", "from", "to"}
		switch f {
		case segment.OrderCount, segment.CartCount:
			return []string{"number"}, period, true
		case segment.TotalSpent, segment.LargestOrder:
			return []string{"amount_tl"}, period, true
		}
	}
	return nil, nil, false
}

func readCondition(id string, f segment.Field, op segment.Operator, keys map[string]json.RawMessage, found *problems) segment.Condition {
	c := segment.Condition{Field: f, Operator: op}
	value, period, known := valueOf(f, op)
	if !known {
		return c
	}
	given := false
	for _, key := range valueKeys {
		if _, ok := keys[key]; !ok {
			continue
		}
		switch {
		case slices.Contains(value, key):
			given = true
		case !slices.Contains(period, key):
			found.add(id, "unexpected_key", "%s with %s does not take %s.", f, op, key)
		}
	}
	if len(value) > 0 && !given {
		found.add(id, "missing_value", "%s with %s needs %s.", f, op, strings.Join(value, " or "))
		return c
	}

	invalid := func(key, want string) { found.add(id, "invalid_value", "%s must be %s.", key, want) }
	integer := func(key string) (int64, bool) {
		raw, ok := keys[key]
		if !ok {
			return 0, false
		}
		n, err := strconv.ParseInt(string(raw), 10, 64)
		if err != nil {
			invalid(key, "a whole number")
		}
		return n, err == nil
	}
	day := func(key string) *calendar.Date {
		raw, ok := keys[key]
		if !ok {
			return nil
		}
		var s string
		err := json.Unmarshal(raw, &s)
		t, parseErr := time.Parse("2006-01-02", s)
		if err != nil || parseErr != nil {
			invalid(key, "a real day written as YYYY-MM-DD")
			return nil
		}
		return &calendar.Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}
	}

	switch {
	case slices.Contains(value, "cities"):
		var cities segment.Cities
		if json.Unmarshal(keys["cities"], &cities) != nil {
			invalid("cities", "a list of province names")
		}
		c.Value = cities
	case slices.Contains(value, "date"):
		if d := day("date"); d != nil {
			c.Value = *d
		}
	case slices.Contains(value, "from"):
		c.Value = segment.DateRange{From: day("from"), To: day("to")}
	case slices.Contains(value, "amount_tl"):
		cents, ok := lira(keys["amount_tl"])
		if !ok {
			invalid("amount_tl", "an amount in lira without an exponent, with at most two decimals")
		}
		c.Value = segment.Number(cents)
	case slices.Contains(value, "number"):
		n, _ := integer("number")
		c.Value = segment.Number(n)
	case slices.Contains(value, "last_days"):
		n, _ := integer("last_days")
		c.Value = segment.Number(n)
	}

	if len(period) > 0 {
		if n, ok := integer("last_days"); ok {
			days := int(n)
			c.LastDays = &days
		}
		if from, to := day("from"), day("to"); from != nil || to != nil {
			c.Dates = &segment.DateRange{From: from, To: to}
		}
	}
	return c
}

// Twelve digits of lira are far above the limit of a rule and far below that of
// an int64 in cents.
var amount = regexp.MustCompile(`^([0-9]{1,12})(?:\.([0-9]{1,2}))?$`)

// lira converts an amount in lira to cents.
func lira(raw json.RawMessage) (int64, bool) {
	parts := amount.FindSubmatch(raw)
	if parts == nil {
		return 0, false
	}
	cents, err := strconv.ParseInt(string(parts[1])+(string(parts[2]) + "00")[:2], 10, 64)
	return cents, err == nil
}
