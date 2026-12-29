package composer_test

import (
	"bufio"
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/segment"
)

func TestACityOnTheWrongSideIsSeen(t *testing.T) {
	for _, c := range []struct {
		brief       string
		right, turn segment.Condition
		found       []string
	}{
		{"Ankara hariç herkese", out("Ankara"), in("Ankara"), []string{"Ankara"}},
		{"ANKARA HARİÇ HERKESE", out("Ankara"), in("Ankara"), []string{"Ankara"}},
		{"İstanbul dışındaki müşterilere", out("İstanbul"), in("İstanbul"), []string{"İstanbul"}},
		{"Ankara, İzmir ve Bursa dışında kalanlara", out("Ankara", "İzmir", "Bursa"), in("Ankara", "İzmir", "Bursa"), []string{"Ankara", "Bursa", "İzmir"}},
		{"Konya'da yaşamayanlara", out("Konya"), in("Konya"), []string{"Konya"}},
		{"Konya'da olmayanlara", out("Konya"), in("Konya"), []string{"Konya"}},
		{"Ankara'daki müşterilere", in("Ankara"), out("Ankara"), []string{"Ankara"}},
		{"Son 30 günde almayan İzmirlilere", in("İzmir"), out("İzmir"), []string{"İzmir"}},
	} {
		if got := composer.Differences(c.brief, all(t, c.right)); len(got) != 0 {
			t.Errorf("%q with the right rule: %v, want none", c.brief, got)
		}
		var want []composer.Difference
		for _, city := range c.found {
			want = append(want, composer.Difference{Code: composer.CityReversed, Found: city})
		}
		if got := composer.Differences(c.brief, all(t, c.turn)); !slices.Equal(got, want) {
			t.Errorf("%q with the rule turned round: %v, want %v", c.brief, got, want)
		}
	}
	// Each province by itself: one is wanted, the other is not.
	const both = "İzmir'dekilere, Ankara hariç"
	if got := composer.Differences(both, all(t, in("İzmir"), out("Ankara"))); len(got) != 0 {
		t.Errorf("%q with the right rule: %v, want none", both, got)
	}
	if got := composer.Differences(both, all(t, in("İzmir", "Ankara"))); !slices.Equal(got, []composer.Difference{{Code: composer.CityReversed, Found: "Ankara"}}) {
		t.Errorf("%q with both chosen: %v, want Ankara reversed", both, got)
	}
}

// The clear briefs of ticket 04, with their right cities and with these turned round.
func TestReversedCitiesOfTheCollectedBriefs(t *testing.T) {
	city := regexp.MustCompile(`(?i)city (not )?in \[([^\]]+)\]`)
	comma := regexp.MustCompile(`, *`)
	reversed := func(brief string, rule segment.Rule) bool {
		return slices.ContainsFunc(composer.Differences(brief, rule), func(d composer.Difference) bool { return d.Code == composer.CityReversed })
	}
	total, missed, wrong := 0, 0, 0
	for _, name := range []string{"first", "second", "third"} {
		f, err := os.Open("../mockllm/testdata/" + name + ".jsonl")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		for lines := bufio.NewScanner(f); lines.Scan(); {
			var b struct{ Kind, Brief, Means string }
			if json.Unmarshal(lines.Bytes(), &b) != nil || b.Kind != "clear" {
				continue
			}
			var right, turned []segment.Node
			for _, m := range city.FindAllStringSubmatch(b.Means, -1) {
				a, z := in(comma.Split(m[2], -1)...), out(comma.Split(m[2], -1)...)
				if m[1] != "" {
					a, z = z, a
				}
				right, turned = append(right, a), append(turned, z)
			}
			if len(right) == 0 {
				continue
			}
			total++
			if reversed(b.Brief, all(t, right...)) {
				wrong++
				t.Logf("right rule: %s", b.Brief)
			}
			if !reversed(b.Brief, all(t, turned...)) {
				missed++
				t.Logf("turned rule is not seen: %s", b.Brief)
			}
		}
	}
	t.Logf("%d briefs with a city: %d turned rules missed, %d warnings on right rules", total, missed, wrong)
	if total < 100 || missed > 3 || wrong > 2 {
		t.Error("want at most 3 missed and 2 wrong warnings")
	}
}
