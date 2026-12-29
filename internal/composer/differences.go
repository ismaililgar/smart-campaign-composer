package composer

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"campaign-composer/internal/person"
	"campaign-composer/internal/segment"
)

// Difference is something that the brief and the rule do not share.
type Difference struct {
	Code  DifferenceCode
	Found string // a province, or a number of days
}

// DifferenceCode says on which side Found is missing.
type DifferenceCode string

const (
	CityNotInRule  DifferenceCode = "city_not_in_rule"
	CityNotInBrief DifferenceCode = "city_not_in_brief"
	DaysNotInBrief DifferenceCode = "days_not_in_brief"
	// CityReversed: the brief wants the province and the rule leaves it out, or
	// the other way round.
	CityReversed DifferenceCode = "city_reversed"
	// PeriodShared: the brief names a period once, and the rule has it for the cart
	// and for "no order" too. Found is empty.
	PeriodShared DifferenceCode = "period_shared"
	// AfterLastCart: the rule wants no order after the last cart addition, which
	// nothing in the brief says. Found is empty.
	AfterLastCart DifferenceCode = "after_last_cart"
)

// Differences compares the provinces and the days of the brief with those of the
// rule, without the LLM. A difference is a reason to look again, no proof.
func Differences(brief string, rule segment.Rule, answers ...Answer) []Difference {
	stated := strings.Join(written(brief, answers), " ; ")
	// What an option says may be left out of the rule, but it is no invention.
	known := stated
	for _, a := range answers {
		known += " ; " + a.Text
	}
	cities, days := map[string]side{}, map[int]bool{}
	if root, ok := rule.Root(); ok {
		valuesOf(root, cities, days)
	}
	var all []Difference
	inBrief := citiesOf(stated)
	for _, city := range slices.Sorted(maps.Keys(inBrief)) {
		if _, ok := cities[city]; !ok {
			all = append(all, Difference{CityNotInRule, city})
		}
	}
	inOptions := citiesOf(known)
	for _, city := range slices.Sorted(maps.Keys(cities)) {
		if _, ok := inOptions[city]; !ok {
			all = append(all, Difference{CityNotInBrief, city})
		}
	}
	for _, city := range slices.Sorted(maps.Keys(cities)) {
		// One that stands on both sides says nothing.
		if s, ok := inBrief[city]; ok && s != both && cities[city] != both && s != cities[city] {
			all = append(all, Difference{CityReversed, city})
		}
	}
	periods := periodsOf(known)
	for _, n := range slices.Sorted(maps.Keys(days)) {
		if !slices.ContainsFunc(periods, func(p span) bool { return p.from <= n && n <= p.to }) {
			all = append(all, Difference{DaysNotInBrief, strconv.Itoa(n)})
		}
	}
	return append(all, readings(known, rule)...)
}

// side says whether a province is wanted, left out, or both in different places.
type side int

const (
	wanted side = 1 << iota
	leftOut
	both = wanted | leftOut
)

// valuesOf collects the provinces and the numbers of days below g.
func valuesOf(g segment.Group, cities map[string]side, days map[int]bool) {
	for _, child := range g.Children {
		switch n := child.(type) {
		case segment.Group:
			valuesOf(n, cities, days)
		case segment.Condition:
			if n.LastDays != nil {
				days[*n.LastDays] = true
			}
			switch v := n.Value.(type) {
			case segment.Cities:
				on := wanted
				if n.Operator == segment.NotIn {
					on = leftOut
				}
				for _, city := range v {
					cities[city] |= on
				}
			case segment.Number:
				if n.Operator == segment.InLastDays || n.Operator == segment.NotInLastDays {
					days[int(v)] = true
				}
			}
		}
	}
}

// plainLetters writes s in small letters without Turkish signs, as many type.
func plainLetters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		if plain, ok := plainOf[r]; ok {
			return plain
		}
		return r
	}, lower(s))
}

var plainOf = map[rune]rune{'ç': 'c', 'ğ': 'g', 'ı': 'i', 'ö': 'o', 'ş': 's', 'ü': 'u', 'â': 'a', 'î': 'i', 'û': 'u',
	'’': '\'', '‘': '\'', '´': '\'', '`': '\''}

// provinceNames are the provinces by their plain letters, with the names in common use.
var provinceNames = func() map[string]string {
	m := map[string]string{"antep": "Gaziantep", "urfa": "Şanlıurfa", "maras": "Kahramanmaraş",
		"afyon": "Afyonkarahisar", "icel": "Mersin"}
	for _, name := range person.Provinces {
		m[plainLetters(name)] = name
	}
	return m
}()

// provinceWord is a province with an ending. Without an apostrophe only the
// endings of place count: "ordunun" is rather the army than Ordu.
var provinceWord = regexp.MustCompile(`^(` + strings.Join(slices.Sorted(maps.Keys(provinceNames)), "|") + `)` +
	`(?:'[a-z]*|(?:n?[dt][ae]n?(?:ki)?|l[iu]|y?[ae])(?:l[ae]r[a-z]*)?)?$`)

var words = regexp.MustCompile(`[\p{L}\p{N}']+|[^\s]`)

// leavesOut are the words after a province that leave it out: "Ankara hariç",
// "Konya'da yaşamayan".
var leavesOut = regexp.MustCompile(`^(?:haric|disinda|disari|(?:ol|yasa|otur|bulun)ma(?:yan|z))`)

// citiesOf reads the provinces of text, each with the side it is on.
func citiesOf(text string) map[string]side {
	cities := map[string]side{}
	all := words.FindAllString(plainLetters(text), -1)
	var list []string // provinces that share what follows: "Ankara, İzmir ve Bursa dışında"
	end := func(s side) {
		for _, city := range list {
			cities[city] |= s
		}
		list = nil
	}
	ended := false // the last province has an ending, so another one starts a new list
	for i, word := range all {
		m := provinceWord.FindStringSubmatch(word)
		switch {
		case m != nil:
			if ended {
				end(wanted)
			}
			list, ended = append(list, provinceNames[m[1]]), word != m[1]
		case len(list) == 0:
		case leavesOut.MatchString(word) && !(i+1 < len(all) && strings.HasPrefix(all[i+1], "degil")):
			end(leftOut)
			ended = false
		case !slices.Contains([]string{",", "/", "-", "ve", "veya", "ya", "da", "de", "ile", "hem", "il", "ili", "illeri", "sehri"}, word):
			end(wanted)
			ended = false
		}
	}
	end(wanted)
	return cities
}

// span is the numbers of days that a period may mean: a month has 28 to 31. past:
// it says that it lies behind us, as in "son 30 günde" or "30 gündür".
type span struct {
	from, to int
	past     bool
}

var units = map[string]struct{ from, to float64 }{
	"gun": {1, 1}, "hafta": {7, 7}, "ay": {28, 31}, "yil": {360, 366}, "sene": {360, 366}, "saat": {1. / 24, 1. / 24},
}

var (
	unitWord = regexp.MustCompile(`^(gun|hafta|ay|yil|sene|saat)(?:'?(?:l[iu]k|[dt][iu]r|[dt][ae]n?(?:ki)?|l[ae]r|s?[iu]n?|y?[ae]))*$`)
	since    = regexp.MustCompile(`^[a-z]+'?(?:d[iu]r)`) // "gündür"
	// numberWord is a number up to 99 in one word or a part of one.
	numberWord = regexp.MustCompile(`^(on|yirmi|otuz|kirk|elli|altmis|yetmis|seksen|doksan)?(bir|iki|uc|dort|bes|alti|yedi|sekiz|dokuz)?$`)
	numbers    = map[string]float64{"": 0, "bir": 1, "iki": 2, "uc": 3, "dort": 4, "bes": 5, "alti": 6, "yedi": 7,
		"sekiz": 8, "dokuz": 9, "on": 10, "yirmi": 20, "otuz": 30, "kirk": 40, "elli": 50, "altmis": 60, "yetmis": 70,
		"seksen": 80, "doksan": 90, "yuz": 100, "yarim": 0.5}
)

// periodsOf reads the periods of text: "son 3 ayda", "kırk beş gündür", "geçen hafta".
func periodsOf(text string) (all []span) {
	var counts []float64 // of the unit that may follow: two in "3-6 ay"
	joins := false       // the next number belongs to the last count
	past := false        // "son" or "geçen" stands before the count
	list := append(words.FindAllString(plainLetters(text), -1), "")
	for i, word := range list[:len(list)-1] {
		n, isNumber := numbers[word]
		if parts := numberWord.FindStringSubmatch(word); parts != nil {
			n, isNumber = numbers[parts[1]]+numbers[parts[2]], true
		} else if digits, err := strconv.Atoi(word); err == nil {
			n, isNumber = float64(digits), true
		}
		unit := unitWord.FindStringSubmatch(word)
		switch {
		case word == "son" || word == "gecen":
			past, counts = true, nil
		case word == "bucuk" && len(counts) > 0:
			counts[len(counts)-1] += 0.5
		case isNumber && joins && n < counts[len(counts)-1]:
			counts[len(counts)-1] += n
		case isNumber:
			counts = append(counts, n)
		case unit != nil:
			if len(counts) == 0 {
				counts = []float64{1} // "geçen hafta", "bu ay"
			}
			for _, count := range counts {
				u := units[unit[1]]
				all = append(all, span{int(count * u.from), int(count*u.to + 0.99),
					past || since.MatchString(word) || list[i+1] == "beri" || list[i+1] == "boyunca"})
			}
			past, counts = false, nil
		case strings.HasPrefix(word, "bugun"):
			all, counts = append(all, span{1, 1, true}), nil
		case strings.HasPrefix(word, "dun"):
			all, counts = append(all, span{1, 2, true}), nil
		case !slices.Contains([]string{"-", "–", ",", "/", "ila", "ile", "ve", "veya", "ya", "da"}, word):
			past, counts = false, nil
		}
		joins = isNumber && len(word) > 0 && !unicode.IsDigit(rune(word[0]))
	}
	return all
}
