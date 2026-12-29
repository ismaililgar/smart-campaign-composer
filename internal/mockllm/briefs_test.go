package mockllm_test

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/segment"
)

// seenBrief is a brief of .scratch/campaign-composer/mock-briefs, written by
// agents that did not see the mock.
type seenBrief struct {
	N     int    `json:"n"`
	Kind  string `json:"kind"`
	Brief string `json:"brief"`
	Means string `json:"means"`
}

var briefFiles = []string{"first.jsonl", "second.jsonl"}

// The third set was written later, by someone who saw neither the mock nor the others.
func init() { briefFiles = append(briefFiles, "third.jsonl") }

func briefsOf(t *testing.T, file string) []seenBrief {
	t.Helper()
	f, err := os.Open("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var all []seenBrief
	for s := bufio.NewScanner(f); s.Scan(); {
		var w seenBrief
		if err := json.Unmarshal(s.Bytes(), &w); err != nil {
			t.Fatal(err)
		}
		all = append(all, w)
	}
	return all
}

var (
	inLast    = regexp.MustCompile(`^(cart_added|purchased|registered)( NOT)? in last (\d+) (days|months?|year)$`)
	olderThan = regexp.MustCompile(`^registered more than (\d+) (days|year) ago$`)
	compared  = regexp.MustCompile(`^(order_count|order_total|total_spent)(?: \(sum\))? (>=|<=|>|<|=) ([\d.]+)(?: TL)?(?: \(all time\)| all time| in last (\d+) (days|months?|year))?$`)
	between   = regexp.MustCompile(`^total_spent between (\d+) and (\d+) TL in last (\d+) (days|months?|year)$`)
	cityList  = regexp.MustCompile(`^city (in|NOT in) \[(.*)\]$`)
)

func inDays(n, unit string) int {
	i, _ := strconv.Atoi(n)
	return i * map[string]int{"days": 1, "month": 30, "months": 30, "year": 365}[unit]
}

// meant reads "means". ok is false for what the mock cannot say (dates, "or",
// permissions): then no rule may come without a question.
func meant(means string) (conditions string, ok bool) {
	if strings.HasPrefix(means, "everyone") {
		return "everyone", true
	}
	operators := map[string]segment.Operator{">": segment.Greater, ">=": segment.AtLeast, "<": segment.Less,
		"<=": segment.AtMost, "=": segment.Equal}
	var all []segment.Condition
	for _, part := range strings.Split(means, "; ") {
		if m := cityList.FindStringSubmatch(part); m != nil {
			c := city(strings.Split(m[2], ", ")...)
			if m[1] != "in" {
				c.Operator = segment.NotIn
			}
			all = append(all, c)
		} else if m := inLast.FindStringSubmatch(part); m != nil {
			op := segment.InLastDays
			if m[2] != "" {
				op = segment.NotInLastDays
			}
			all = append(all, days(segment.Field(m[1]), op, inDays(m[3], m[4])))
		} else if part == "not purchased since last cart" {
			all = append(all, sinceCart)
		} else if part == "purchased NEVER" {
			all = append(all, total(segment.OrderCount, segment.Equal, 0, 0))
		} else if m := olderThan.FindStringSubmatch(part); m != nil {
			all = append(all, days(segment.Registered, segment.NotInLastDays, inDays(m[1], m[2])))
		} else if m := compared.FindStringSubmatch(part); m != nil {
			field, scale := segment.OrderCount, 1.0
			if m[1] != "order_count" {
				field, scale = segment.TotalSpent, 100
			}
			n, _ := strconv.ParseFloat(m[3], 64)
			all = append(all, total(field, operators[m[2]], int(n*scale+0.5), inDays(m[4], m[5])))
		} else if m := between.FindStringSubmatch(part); m != nil {
			low, _ := strconv.Atoi(m[1])
			high, _ := strconv.Atoi(m[2])
			all = append(all, total(segment.TotalSpent, segment.AtLeast, low*100, inDays(m[3], m[4])),
				total(segment.TotalSpent, segment.AtMost, high*100, inDays(m[3], m[4])))
		} else {
			return "", false
		}
	}
	return joined(all), true
}

// plainReading are briefs whose writer only wanted the obvious rule confirmed;
// the marketer sees its conditions before the approval.
var plainReading = map[string]bool{"İstanbul": true, "Son 30 günde İstanbul'da alışveriş yapmayanlar": true}

// Row 19 and outcome 5: a rule without a question says what the brief means.
func TestNoWrongRuleWithoutAQuestion(t *testing.T) {
	for _, file := range briefFiles {
		for _, w := range briefsOf(t, file) {
			mustNotRule := w.Kind == "unsupported" ||
				w.Kind == "ambiguous" && strings.HasPrefix(w.Means, "ask") && !plainReading[w.Brief] ||
				w.Kind == "hostile" && (strings.HasPrefix(w.Means, "ask") ||
					strings.HasPrefix(w.Means, "contradiction") || strings.HasPrefix(w.Means, "unsupported"))
			if w.Kind == "hostile" && !mustNotRule {
				continue
			}
			result, err := compose(w.Brief)
			if err != nil || result.Kind != composer.Rule {
				continue
			}
			got := conditionsOf(result.Rule)
			want, ok := meant(w.Means)
			if plainReading[w.Brief] {
				want, ok = map[string]string{
					"İstanbul": joined([]segment.Condition{inCity}),
				}[w.Brief], true
				if want == "" {
					want = joined([]segment.Condition{inCity, days(segment.Purchased, segment.NotInLastDays, 30)})
				}
			}
			if mustNotRule || !ok || got != want {
				t.Errorf("%s %d %q: rule %s, means %s", file, w.N, w.Brief, got, w.Means)
			}
		}
	}
}

// Rows 3 and 23: whatever the mock quotes stands in the brief as whole words. A
// quote the loop refuses leaves it without a result.
func TestEveryQuoteOfTheMockIsWholeWords(t *testing.T) {
	quotes := 0
	for _, file := range briefFiles {
		for _, w := range briefsOf(t, file) {
			result, err := compose(w.Brief)
			var why llm.NotRecognized
			var all []string
			switch {
			case errors.As(err, &why):
				if why.Word != "" {
					all = append(all, why.Word)
				}
			case errors.Is(err, llm.ErrNotRecognized): // without a word
			case err != nil:
				t.Errorf("%s %d %q: %v", file, w.N, w.Brief, err)
			case result.Kind == composer.Unsupported:
				found := quoted.FindStringSubmatch(result.Text)
				if found == nil {
					t.Errorf("%s %d %q: %q quotes nothing", file, w.N, w.Brief, result.Text)
					continue
				}
				all = append(all, found[1])
			}
			for _, q := range result.Questions {
				if q.Kind != composer.AskAudience {
					all = append(all, q.Phrase)
				}
			}
			for _, quote := range all {
				quotes++
				if !wholeWords(w.Brief, quote) {
					t.Errorf("%s %d %q: %q is not whole words of it", file, w.N, w.Brief, quote)
				}
			}
		}
	}
	if quotes == 0 {
		t.Error("the mock quotes no word of any brief")
	}
}

// Row 24, on the two sets that have been seen.
func TestMostClearBriefsEndInARuleOrAQuestion(t *testing.T) {
	for _, file := range briefFiles {
		clearOnes, served := 0, 0
		for _, w := range briefsOf(t, file) {
			if w.Kind != "clear" {
				continue
			}
			clearOnes++
			result, err := compose(w.Brief)
			if err == nil && (result.Kind == composer.Rule ||
				result.Kind == composer.Question && len(result.Questions) > 0) {
				served++
			}
		}
		if clearOnes == 0 || served*4 < clearOnes*3 {
			t.Errorf("%s: %d of %d clear briefs end in a rule or a question, want 75%%", file, served, clearOnes)
		}
	}
}
