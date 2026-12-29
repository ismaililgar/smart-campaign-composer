package mockllm

// This file reads the provinces a brief names.

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"campaign-composer/internal/person"
)

// provinces are the names by their folded form, with the names in common use.
var provinces = func() map[string]string {
	m := map[string]string{"antep": "Gaziantep", "urfa": "Şanlıurfa", "maras": "Kahramanmaraş",
		"afyon": "Afyonkarahisar", "icel": "Mersin"}
	for _, name := range person.Provinces {
		m[fold(name)] = name
	}
	return m
}()

var (
	provinceName = `(?:` + strings.Join(slices.Sorted(maps.Keys(provinces)), "|") + `)`
	// "'daki", "'dakilere", "'da ki", "lılara"
	provinceEnding = `(?:'?(?:n?da|n?de|ta|te)(?: ?ki)?(?:(?:ler|lar)(?:e|a|imize)?)?|'?l[iu](?:(?:lar|ler)(?:a|e)?)?)`
	provinceWord   = provinceName + provinceEnding + `?`
	cityPattern    = pattern(`(?:hem )?(?P<list>` + provinceWord + `(?: (?:(?:,|ve|veya|ya da|ile|hem) )?` + provinceWord + `)*)` +
		`(?: bu (?:[0-9]+ )?il(?:deki|de)(?:ler(?:e)?)?)?(?P<out> (?:disinda(?:ki(?:ler(?:e)?)?)?|haric))?(?: (?:il|ilin|iller|illerin|sehrin)(?:de|den)(?:ki(?:ler(?:e)?)?)?)?`)
	// "Mersin'den olan" is from there; "Mersin'den sipariş veren" is not.
	fromPattern = pattern(`(?P<list>` + provinceName + `)'?(?:dan|den|tan|ten) (?:olan|olup)`)
	oneProvince = regexp.MustCompile(`^(` + provinceName + `)(` + provinceEnding + `)?$`)
)

// cities reads the provinces; fine is false if they cannot be said as one
// condition.
func cities(s *scan) (all []*condition, fine bool) {
	fine = true
	for _, m := range append(s.take(fromPattern, "@"), s.take(cityPattern, "@")...) {
		out := m.groups["out"] != ""
		var names []string
		for _, word := range strings.Fields(m.groups["list"]) {
			part := oneProvince.FindStringSubmatch(word)
			if part == nil {
				continue
			}
			name := provinces[part[1]]
			// "İstanbul'daki, Ankara hariç" excludes only Ankara.
			fine = fine && !slices.Contains(names, name) && !(out && part[2] != "")
			names = append(names, name)
		}
		operator := "in"
		if out {
			operator = "not_in"
		}
		c := newCondition(m, "city", operator)
		c.values["cities"] = names
		all = append(all, c)
	}
	return all, fine
}
