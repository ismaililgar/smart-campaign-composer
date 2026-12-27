package db_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

func anyOf(nodes ...segment.Node) segment.Group {
	return segment.Group{Connective: segment.Or, Children: nodes}
}

func every(nodes ...segment.Node) segment.Group {
	return segment.Group{Connective: segment.And, Children: nodes}
}

func rootRule(t *testing.T, root segment.Group) segment.Rule {
	t.Helper()
	rule, err := segment.New(root)
	if err != nil {
		t.Fatalf("rule: %v", err)
	}
	return rule
}

var (
	inTwo      = cond(segment.City, segment.In, segment.Cities{"İzmir", "Van"})
	twoSwapped = cond(segment.City, segment.In, segment.Cities{"Van", "İzmir"})
	everCart   = cond(segment.CartAdded, segment.Ever, nil)
	orders     = cond(segment.OrderCount, segment.AtLeast, segment.Number(3))
	bought     = cond(segment.Purchased, segment.NotInLastDays, segment.Number(30))
)

// threeLevels has groups and conditions at every level of nesting.
func threeLevels() segment.Group {
	return every(inTwo, anyOf(everCart, every(orders, bought)))
}

// Row 36 and S1: the same segment rule in another order is the same rule.
func TestARuleInAnotherOrderIsARepeat(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, customer{carts: []time.Time{daysAgo(1, 12, 0, 0)}})
	approved := func(brief string, root segment.Group) int64 {
		t.Helper()
		id := readyCampaign(t, f.store, brief, rootRule(t, root)).ID
		approveByHand(t, f.pool, id)
		return id
	}
	same := []int64{
		approved("root", every(anyOf(everCart, every(orders, bought)), inTwo)),
		approved("middle", every(inTwo, anyOf(every(orders, bought), everCart))),
		approved("innermost", every(inTwo, anyOf(everCart, every(bought, orders)))),
		approved("cities", every(twoSwapped, anyOf(everCart, every(orders, bought)))),
		approved("all of them", every(anyOf(every(bought, orders), everCart), twoSwapped)),
	}
	for name, other := range map[string]segment.Group{
		"the connective of the root": anyOf(inTwo, anyOf(everCart, every(orders, bought))),
		"an inner connective":        every(inTwo, anyOf(everCart, anyOf(orders, bought))),
		"a middle connective":        every(inTwo, every(everCart, every(orders, bought))),
		"an operator": every(inTwo, anyOf(everCart,
			every(cond(segment.OrderCount, segment.AtMost, segment.Number(3)), bought))),
		"a value": every(inTwo, anyOf(everCart,
			every(cond(segment.OrderCount, segment.AtLeast, segment.Number(4)), bought))),
		"a city":              every(cond(segment.City, segment.In, segment.Cities{"İzmir", "Muş"}), anyOf(everCart, every(orders, bought))),
		"a condition more":    every(inTwo, anyOf(everCart, every(orders, bought)), everCart),
		"a condition less":    every(inTwo, anyOf(everCart, every(orders))),
		"moved to the middle": every(inTwo, anyOf(everCart, bought, every(orders))),
		"moved to the root":   every(inTwo, bought, anyOf(everCart, every(orders))),
		"two changed places":  every(everCart, anyOf(inTwo, every(orders, bought))),
	} {
		approved(name, other)
	}

	id := readyCampaign(t, f.store, "new", rootRule(t, threeLevels())).ID
	produce(t, f.store, id, personalTexts, "")
	p := preview(t, f.store, id, now)
	var named []int64
	for _, r := range p.Repeats {
		named = append(named, r.ID)
		if !r.SameRule || r.SameBrief {
			t.Errorf("repeat %+v, want the same rule only", r)
		}
	}
	slices.Sort(named)
	if !slices.Equal(named, same) {
		t.Errorf("repeats %v, want %v", named, same)
	}
	a := seen(t, f.store, id)
	a.Repeats = nil
	notApproved(t, f, "not confirmed", id, a, now, db.ErrRepeat)
	for _, missing := range same {
		a.Repeats = slices.DeleteFunc(slices.Clone(same), func(i int64) bool { return i == missing })
		notApproved(t, f, "one of them not confirmed", id, a, now, db.ErrRepeat)
	}
	a.Repeats = same
	if _, err := f.store.Approve(ctx, id, a, now); err != nil {
		t.Errorf("confirmed: %v", err)
	}
}

// Row 46: two orderings of one rule, approved at the same time.
func TestOfOneRuleInTwoOrdersApprovedAtTheSameTimeOneIsApproved(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, customer{carts: []time.Time{daysAgo(1, 12, 0, 0)}})
	var ids []int64
	var approvals []db.Approval
	for brief, root := range map[string]segment.Group{
		"one":   threeLevels(),
		"other": every(anyOf(every(bought, orders), everCart), twoSwapped),
	} {
		id := readyCampaign(t, f.store, brief, rootRule(t, root)).ID
		produce(t, f.store, id, personalTexts, "")
		ids = append(ids, id)
		approvals = append(approvals, seen(t, f.store, id))
	}
	wide := wideStore(t, f.pool)
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// No message can be written until both approvals are under way.
	if _, err := tx.Exec(ctx, "LOCK TABLE messages IN SHARE MODE"); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 2)
	for i := range ids {
		go func() {
			_, err := wide.Approve(ctx, ids[i], approvals[i], now)
			ended <- err
		}()
	}
	waitForLocks(t, f.pool, 2)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	first, second := <-ended, <-ended
	if (first == nil) == (second == nil) || !errors.Is(errors.Join(first, second), db.ErrRepeat) {
		t.Errorf("errors %v and %v, want one approved and one ErrRepeat", first, second)
	}
	if n := queryInt(t, f.pool, "SELECT count(*) FROM messages"); n != 2 {
		t.Errorf("%d messages, want 2", n)
	}
}
