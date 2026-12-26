package segment_test

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/segment"
)

// sharedTree builds the same tree with fresh memory on every call.
func sharedTree() segment.Group {
	november := func() segment.DateRange {
		return dates(date(2025, time.November, 1), date(2025, time.November, 30))
	}
	return and(
		cond(segment.City, segment.In, segment.Cities{"İzmir"}),
		period(segment.OrderCount, segment.AtLeast, segment.Number(3), 30),
		cond(segment.CartAdded, segment.InDates, november()),
		dated(cond(segment.TotalSpent, segment.AtLeast, segment.Number(3)), november()),
		or(cond(segment.PurchasedAfterLastCart, segment.Yes, nil)),
	)
}

// ownValues are the values one reader writes into its copy and no other does.
type ownValues struct {
	city     string
	days     int
	from, to calendar.Date
}

func valuesOf(reader int) ownValues {
	return ownValues{
		city: fmt.Sprintf("city %d", reader),
		days: 100 + reader,
		from: calendar.Date{Year: 3000 + reader, Month: time.January, Day: 1},
		to:   calendar.Date{Year: 4000 + reader, Month: time.January, Day: 1},
	}
}

func write(tree segment.Group, own ownValues) {
	tree.Children[0].(segment.Condition).Value.(segment.Cities)[0] = own.city
	*tree.Children[1].(segment.Condition).LastDays = own.days
	value := tree.Children[2].(segment.Condition).Value.(segment.DateRange)
	*value.From, *value.To = own.from, own.to
	between := tree.Children[3].(segment.Condition).Dates
	*between.From, *between.To = own.from, own.to
	tree.Children[4].(segment.Group).Children[0] = cond(segment.City, segment.In, segment.Cities{own.city})
}

// written returns the values write left in the tree.
func written(tree segment.Group) []any {
	value := tree.Children[2].(segment.Condition).Value.(segment.DateRange)
	between := tree.Children[3].(segment.Condition).Dates
	child := tree.Children[4].(segment.Group).Children[0].(segment.Condition)
	cities, _ := child.Value.(segment.Cities)
	return []any{
		tree.Children[0].(segment.Condition).Value.(segment.Cities)[0],
		*tree.Children[1].(segment.Condition).LastDays,
		*value.From, *value.To,
		*between.From, *between.To,
		fmt.Sprint(cities),
	}
}

func wantWritten(own ownValues) []any {
	return []any{own.city, own.days, own.from, own.to, own.from, own.to, "[" + own.city + "]"}
}

// Test 67: readers of one rule change only their own copies.
func TestConcurrentReadersOfARuleSeeOnlyTheirOwnChanges(t *testing.T) {
	rule, err := segment.New(sharedTree())
	if err != nil {
		t.Fatal(err)
	}
	want := rule.Describe()

	const readers = 50
	var changed, done sync.WaitGroup
	changed.Add(readers)
	for reader := range readers {
		done.Go(func() {
			own := valuesOf(reader)
			tree, ok := rule.Root()
			write(tree, own)
			// Every reader has written before any looks, so a shared value
			// cannot go unnoticed however the goroutines are scheduled.
			changed.Done()
			changed.Wait()

			if got := written(tree); !ok || !reflect.DeepEqual(got, wantWritten(own)) {
				t.Errorf("reader %d: got %v, want %v", reader, got, wantWritten(own))
			}
			if got := rule.Describe(); !reflect.DeepEqual(got, want) {
				t.Errorf("reader %d: the rule changed: %+v", reader, got)
			}
			if rule.IsEveryone() {
				t.Errorf("reader %d: the rule became everyone", reader)
			}
		})
	}
	done.Wait()

	if got, _ := rule.Root(); !reflect.DeepEqual(got, sharedTree()) {
		t.Errorf("the rule changed: %+v", got)
	}
}
