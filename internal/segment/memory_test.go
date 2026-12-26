package segment_test

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"campaign-composer/internal/segment"
)

// Test 66: the tree given to New, the tree inside the rule and the trees Root
// returns share no memory that one of them could change for another. The trees
// are walked with reflection, so a slice, pointer or map added to them later is
// compared too.
func TestTreesOfARuleShareNoMemory(t *testing.T) {
	for field, ops := range segment.Operators {
		for _, op := range ops {
			i := slices.IndexFunc(allowedPairs, func(c segment.Condition) bool {
				return c.Field == field && c.Operator == op
			})
			if i < 0 {
				t.Errorf("%s %s: not in allowedPairs", field, op)
				continue
			}
			checkNoSharedMemory(t, fmt.Sprintf("%s %s", field, op), allowedPairs[i])
			if !segment.HasPeriod(field) {
				continue
			}
			days := 30
			last, between := allowedPairs[i], allowedPairs[i]
			last.LastDays = &days
			between.Dates = bothEnds()
			checkNoSharedMemory(t, fmt.Sprintf("%s %s in the last days", field, op), last)
			checkNoSharedMemory(t, fmt.Sprintf("%s %s between dates", field, op), between)
		}
	}
}

func bothEnds() *segment.DateRange {
	r := dates(date(2025, time.November, 1), date(2025, time.November, 30))
	return &r
}

// checkNoSharedMemory puts c on each of the three levels of a rule and compares
// the memory of its trees.
func checkNoSharedMemory(t *testing.T, name string, c segment.Condition) {
	t.Helper()
	// Each position gets its own memory.
	own := func() segment.Condition {
		own := c
		switch value := c.Value.(type) {
		case segment.Cities:
			own.Value = slices.Clone(value)
		case segment.DateRange:
			own.Value = *bothEnds()
		}
		if c.LastDays != nil {
			days := *c.LastDays
			own.LastDays = &days
		}
		if c.Dates != nil {
			own.Dates = bothEnds()
		}
		return own
	}
	given := and(own(), or(own(), and(own())))
	fill(t, reflect.ValueOf(&given).Elem())

	rule, err := segment.New(given)
	if err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	first, _ := rule.Root()
	second, _ := rule.Root()
	trees := []struct {
		name string
		tree segment.Group
	}{
		{"the tree given to New", given},
		{"the tree of the rule", *segment.Held(rule)},
		{"the first Root", first},
		{"the second Root", second},
	}
	memory := make([]map[uintptr]string, len(trees))
	for i, tree := range trees {
		memory[i] = map[uintptr]string{}
		collect(t, reflect.ValueOf(tree.tree), "Group", memory[i])
		// The walk must reach everything the tree is known to point to.
		reached := slices.Collect(maps.Values(memory[i]))
		for _, path := range known(c) {
			if !slices.Contains(reached, path) {
				t.Fatalf("%s: %s: the walk did not reach %s", name, tree.name, path)
			}
		}
		// A copy that drops something shares nothing either.
		if !reflect.DeepEqual(tree.tree, given) {
			t.Errorf("%s: %s differs from the given one:\n got  %+v\n want %+v", name, tree.name, tree.tree, given)
		}
	}
	for i := range trees {
		for j := i + 1; j < len(trees); j++ {
			for address, path := range memory[i] {
				if _, shared := memory[j][address]; shared {
					t.Errorf("%s: %s and %s share %s", name, trees[i].name, trees[j].name, path)
				}
			}
		}
	}
}

// known returns the paths of the slices and pointers a tree with c has today.
func known(c segment.Condition) []string {
	paths := []string{"Group.Children"}
	condition := "Group.Children.Condition"
	switch c.Value.(type) {
	case segment.Cities:
		paths = append(paths, condition+".Value")
	case segment.DateRange:
		paths = append(paths, condition+".Value.From", condition+".Value.To")
	}
	if c.LastDays != nil {
		paths = append(paths, condition+".LastDays")
	}
	if c.Dates != nil {
		paths = append(paths, condition+".Dates", condition+".Dates.From", condition+".Dates.To")
	}
	return paths
}

// fill gives every nil slice, pointer and map in v something to point to, so
// that one added later is not passed over for being empty. It leaves the two
// periods of a condition, which the cases set themselves.
func fill(t *testing.T, v reflect.Value) {
	t.Helper()
	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			field := v.Type().Field(i)
			if !field.IsExported() {
				t.Fatalf("%s.%s is unexported: teach this test to fill it", v.Type(), field.Name)
			}
			if v.Type() == reflect.TypeFor[segment.Condition]() {
				if (field.Name == "LastDays" || field.Name == "Dates") && v.Field(i).IsNil() {
					continue
				}
			}
			fill(t, v.Field(i))
		}
	case reflect.Interface:
		if !v.IsNil() {
			// What an interface holds cannot be set in place.
			held := reflect.New(v.Elem().Type()).Elem()
			held.Set(v.Elem())
			fill(t, held)
			v.Set(held)
		} else if v.Type() != reflect.TypeFor[segment.Value]() {
			t.Fatalf("a nil %s: teach this test to fill it", v.Type())
		}
	case reflect.Pointer:
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		fill(t, v.Elem())
	case reflect.Slice:
		if v.Len() == 0 {
			v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		}
		for i := range v.Len() {
			fill(t, v.Index(i))
		}
	case reflect.Map:
		if v.Len() == 0 {
			v.Set(reflect.MakeMap(v.Type()))
			v.SetMapIndex(reflect.Zero(v.Type().Key()), reflect.Zero(v.Type().Elem()))
		}
	case reflect.Array, reflect.Chan, reflect.Func, reflect.UnsafePointer:
		t.Fatalf("a %s: teach this test to fill it", v.Type())
	}
}

// collect records in memory the address of everything in v that can be changed
// through it: what a pointer points to, the elements of a slice and a map.
// Strings cannot be changed, and neither can what an interface holds itself.
func collect(t *testing.T, v reflect.Value, path string, memory map[uintptr]string) {
	t.Helper()
	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			collect(t, v.Field(i), path+"."+v.Type().Field(i).Name, memory)
		}
	case reflect.Interface:
		if v.IsNil() {
			return
		}
		held := v.Elem()
		if held.Type() == reflect.TypeFor[segment.Condition]() {
			path += ".Condition"
		}
		// A nested group has the same paths as the root.
		if held.Type() == reflect.TypeFor[segment.Group]() {
			path = "Group"
		}
		collect(t, held, path, memory)
	case reflect.Pointer:
		if !v.IsNil() {
			memory[v.Pointer()] = path
			collect(t, v.Elem(), path, memory)
		}
	case reflect.Slice:
		// Empty slices may have the same address, and have nothing to change.
		for i := range v.Len() {
			memory[v.Pointer()+uintptr(i)*v.Type().Elem().Size()] = path
			collect(t, v.Index(i), path, memory)
		}
	case reflect.Map:
		if !v.IsNil() {
			memory[v.Pointer()] = path
			for entry := v.MapRange(); entry.Next(); {
				collect(t, entry.Value(), path, memory)
			}
		}
	case reflect.Array, reflect.Chan, reflect.Func, reflect.UnsafePointer:
		t.Fatalf("%s is a %s: teach this test to compare it", path, v.Type())
	}
}
