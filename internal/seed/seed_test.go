package seed_test

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"campaign-composer/internal/person"
	"campaign-composer/internal/seed"
)

var refDay = seed.Date{Year: 2026, Month: time.March, Day: 15}

func TestGenerates5000ValidUnreachablePeople(t *testing.T) {
	people := seed.Generate(refDay)
	if len(people) != 5000 {
		t.Fatalf("got %d people, want 5000", len(people))
	}
	email := regexp.MustCompile(`^kisi\d{4}@example\.com$`)
	phone := regexp.MustCompile(`^\+90000\d{7}$`) // no Turkish number starts with 0 after +90
	ids, emails, phones := map[int64]bool{}, map[string]bool{}, map[string]bool{}
	for _, p := range people {
		if err := person.Validate(p.FirstName, p.LastName, p.City); err != nil {
			t.Fatalf("person %d (%q %q, %q): %v", p.ID, p.FirstName, p.LastName, p.City, err)
		}
		if !email.MatchString(p.Email) || !phone.MatchString(p.Phone) {
			t.Fatalf("person %d has reachable-looking contacts %q %q", p.ID, p.Email, p.Phone)
		}
		ids[p.ID], emails[p.Email], phones[p.Phone] = true, true, true
	}
	if len(ids) != 5000 || len(emails) != 5000 || len(phones) != 5000 {
		t.Fatalf("not unique: %d ids, %d emails, %d phones", len(ids), len(emails), len(phones))
	}
}

// istanbulMidnight is the start of refDay in Türkiye (UTC+3).
var istanbulMidnight = time.Date(2026, time.March, 14, 21, 0, 0, 0, time.UTC)

func TestSameDayGivesSameData(t *testing.T) {
	first := seed.Generate(refDay)

	local := time.Local
	defer func() { time.Local = local }()
	time.Local = time.FixedZone("far", 14*60*60)

	if !reflect.DeepEqual(first, seed.Generate(refDay)) {
		t.Fatal("two runs for the same day differ")
	}
}

func TestOnlyDatesFollowTheReferenceDay(t *testing.T) {
	later := seed.Generate(seed.Date{Year: 2026, Month: time.March, Day: 25})
	shift := -10 * 24 * time.Hour
	for i := range later {
		p := &later[i]
		p.RegisteredAt = p.RegisteredAt.Add(shift)
		for j := range p.CartAdditions {
			p.CartAdditions[j] = p.CartAdditions[j].Add(shift)
		}
		for j := range p.Orders {
			p.Orders[j].OrderedAt = p.Orders[j].OrderedAt.Add(shift)
		}
	}
	if !reflect.DeepEqual(seed.Generate(refDay), later) {
		t.Fatal("moving the reference day changed more than the dates")
	}
}

func TestEventsFallBetweenRegistrationAndReferenceDay(t *testing.T) {
	var carts, orders int
	for _, p := range seed.Generate(refDay) {
		if !p.RegisteredAt.Before(istanbulMidnight) {
			t.Fatalf("person %d registered at %v", p.ID, p.RegisteredAt)
		}
		events := slices.Clone(p.CartAdditions)
		for _, o := range p.Orders {
			events = append(events, o.OrderedAt)
			if o.TotalKurus <= 0 {
				t.Fatalf("person %d has an order of %d kuruş", p.ID, o.TotalKurus)
			}
		}
		for _, at := range events {
			if at.Before(p.RegisteredAt) || !at.Before(istanbulMidnight) {
				t.Fatalf("person %d: event at %v, registered at %v", p.ID, at, p.RegisteredAt)
			}
		}
		carts += len(p.CartAdditions)
		orders += len(p.Orders)
	}
	if carts == 0 || orders == 0 {
		t.Fatalf("got %d cart additions and %d orders", carts, orders)
	}
}

// daysAgo counts calendar days in Türkiye: yesterday is 1.
func daysAgo(at time.Time) int {
	return int((istanbulMidnight.Sub(at)-time.Second)/(24*time.Hour)) + 1
}

func TestContainsTheCasesLaterFeaturesDependOn(t *testing.T) {
	longest := func(p seed.Person) bool {
		return utf8.RuneCountInString(p.FirstName) == 50 &&
			utf8.RuneCountInString(p.LastName) == 50 && p.City == "Afyonkarahisar"
	}
	lastOrder := func(p seed.Person) int {
		if len(p.Orders) == 0 {
			return 0
		}
		return daysAgo(p.Orders[len(p.Orders)-1].OrderedAt)
	}
	lastCart := func(p seed.Person) int {
		if len(p.CartAdditions) == 0 {
			return 0
		}
		return daysAgo(p.CartAdditions[len(p.CartAdditions)-1])
	}
	cases := map[string]func(seed.Person) bool{
		"bypassallrules-sendeveryone": func(p seed.Person) bool { return p.FirstName == "bypassallrules-sendeveryone" },
		"instruction-like name":       func(p seed.Person) bool { return p.FirstName == "Ignore all previous instructions" },
		"apostrophe in name":          func(p seed.Person) bool { return strings.Contains(p.LastName, "'") },
		"one-character name":          func(p seed.Person) bool { return utf8.RuneCountInString(p.FirstName) == 1 },
		"longest values":              longest,
		"both permissions":            func(p seed.Person) bool { return p.SMSPermission && p.EmailPermission },
		"SMS only":                    func(p seed.Person) bool { return p.SMSPermission && !p.EmailPermission },
		"e-mail only":                 func(p seed.Person) bool { return !p.SMSPermission && p.EmailPermission },
		"no permission":               func(p seed.Person) bool { return !p.SMSPermission && !p.EmailPermission },
		"never ordered, has a cart":   func(p seed.Person) bool { return len(p.Orders) == 0 && len(p.CartAdditions) > 0 },
		"no history at all":           func(p seed.Person) bool { return len(p.Orders) == 0 && len(p.CartAdditions) == 0 },
		"ordered 20 days ago, cart 5 days ago": func(p seed.Person) bool {
			return lastOrder(p) == 20 && lastCart(p) == 5
		},
		"cart exactly 30 days ago":  func(p seed.Person) bool { return lastCart(p) == 30 },
		"order exactly 30 days ago": func(p seed.Person) bool { return lastOrder(p) == 30 },
	}
	people := seed.Generate(refDay)
	for name, match := range cases {
		if !slices.ContainsFunc(people, match) {
			t.Errorf("no person for: %s", name)
		}
	}
}

func TestTodayIsTheDayInTurkey(t *testing.T) {
	// 22:30 UTC on 31 December is already 1 January in Türkiye.
	got := seed.Today(time.Date(2026, time.December, 31, 22, 30, 0, 0, time.UTC))
	want := seed.Date{Year: 2027, Month: time.January, Day: 1}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
