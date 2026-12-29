package composer_test

// The questions of the LLM and the reason why a brief is unsupported: the
// backend writes the sentence, the LLM gives a kind, a phrase and the answers.

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/llm"
)

// wire is a question as the LLM writes it. A nil phrase is written as null.
type wire struct {
	Kind    string   `json:"kind"`
	Phrase  *string  `json:"phrase"`
	Options []string `json:"options"`
}

func ptr(s string) *string { return &s }

func asks(t *testing.T, questions ...wire) string {
	t.Helper()
	return encode(t, map[string]any{"questions": questions})
}

func unsupported(t *testing.T, phrase string) string {
	t.Helper()
	return encode(t, map[string]any{"phrase": phrase})
}

func encode(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// one is a good question about phrase.
func one(phrase string, options ...string) wire {
	if len(options) == 0 {
		options = []string{"Birinci", "İkinci"}
	}
	return wire{Kind: "meaning", Phrase: ptr(phrase), Options: options}
}

// taken fails unless the input of tool is the result of the first step.
func taken(t *testing.T, brief, tool, input string, answers ...composer.Answer) composer.Result {
	t.Helper()
	client := &script{responses: []llm.Response{respond(call("t", tool, input)), valid}}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, err := composer.Compose(ctx, client, brief, today, answers...)
	want := composer.Question
	switch tool {
	case composer.ReportUnsupported:
		want = composer.Unsupported
	case composer.ProposeSegment:
		want = composer.Rule
	}
	if err != nil || result.Kind != want || len(client.requests) != 1 {
		back := ""
		if len(client.requests) == 2 {
			last := client.requests[1].Messages
			back = last[len(last)-1].Results[0].Content
		}
		t.Errorf("brief %q, %s %s: got %q after %d requests, %v; want it taken. %s",
			brief, tool, input, result.Kind, len(client.requests), err, back)
	}
	return result
}

// sentBack fails unless the input of tool goes back to the LLM as an error and
// the corrected second call is the result.
func sentBack(t *testing.T, brief, tool, input string, answers ...composer.Answer) {
	t.Helper()
	// The corrected call quotes the first word of the brief.
	word := strings.Fields(brief)[0]
	good, kind := asks(t, one(word, "Düzeltilmiş", "Diğeri")), composer.Question
	switch tool {
	case composer.ReportUnsupported:
		good, kind = unsupported(t, word), composer.Unsupported
	case composer.ProposeSegment:
		good, kind = validInput, composer.Rule
	}
	client := &script{responses: []llm.Response{respond(call("bad", tool, input)), respond(call("good", tool, good))}}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, err := composer.Compose(ctx, client, brief, today, answers...)
	if len(client.requests) != 2 {
		t.Errorf("brief %q, %s %s: %d requests, got %q %+v %q; want it sent back",
			brief, tool, input, len(client.requests), result.Kind, result.Questions, result.Text)
		return
	}
	if err != nil || result.Kind != kind {
		t.Errorf("%s %s: got %q, %v; want the corrected call taken", tool, input, result.Kind, err)
	}
	if kind == composer.Question && (len(result.Questions) != 1 || result.Questions[0].Options[0] != "Düzeltilmiş") {
		t.Errorf("%s %s: got %+v, want the corrected question alone", tool, input, result.Questions)
	}
	messages := client.requests[1].Messages
	back := messages[len(messages)-1].Results
	if len(back) != 1 || back[0].CallID != "bad" || !back[0].IsError || back[0].Content == "" {
		t.Errorf("%s %s: got %+v, want one error result", tool, input, back)
	}
}

var sentences = []struct {
	kind     composer.QuestionKind
	wire     string
	sentence string // of the phrase "alışveriş yapmayan"
}{
	{composer.AskMeaning, "meaning", "“alışveriş yapmayan” ile hangisini kastediyorsunuz?"},
	{composer.AskPeriod, "period", "“alışveriş yapmayan” için hangi zaman aralığı geçerli?"},
	{composer.AskAmount, "amount", "“alışveriş yapmayan” için sınır ne olmalı?"},
	{composer.AskCities, "cities", "“alışveriş yapmayan” ile hangi şehirleri kastediyorsunuz?"},
	{composer.AskConflict, "conflict", "“alışveriş yapmayan” birbiriyle çelişiyor; hangisi geçerli?"},
	{composer.AskAudience, "no_audience", "Mesaj kimlere gitsin?"},
	{composer.AskWord, "word", "“alışveriş yapmayan” mesajı kimin alacağını değiştiriyor mu?"},
}

const shopBrief = "Sepete ekleyip alışveriş yapmayan kişilere indirim gönder"

// Row 1.
func TestEveryKindHasItsSentence(t *testing.T) {
	for _, c := range sentences {
		phrase := "alışveriş yapmayan"
		if c.kind == composer.AskAudience {
			phrase = ""
		}
		asked := composer.Asked{Kind: c.kind, Phrase: phrase, Options: []string{"Birinci", "İkinci"}}
		if got := asked.Text(); got != c.sentence {
			t.Errorf("%s: %q, want %q", c.kind, got, c.sentence)
		}

		q := wire{Kind: c.wire, Phrase: ptr(phrase), Options: asked.Options}
		if c.kind == composer.AskAudience {
			q.Phrase = nil
		}
		result := taken(t, shopBrief, composer.AskClarification, asks(t, q))
		if !reflect.DeepEqual(result.Questions, []composer.Asked{asked}) {
			t.Errorf("%s: got %+v, want %+v", c.kind, result.Questions, asked)
			continue
		}
		if got := result.Questions[0].Text(); got != c.sentence {
			t.Errorf("%s: %q, want %q", c.kind, got, c.sentence)
		}
		if _, ok := result.Rule.Root(); ok {
			t.Errorf("%s: there is a rule", c.kind)
		}
	}
}

// Row 1: all questions come at once, in the order the LLM gave them.
func TestOneToThreeQuestionsWithTwoToFourOptions(t *testing.T) {
	all := []wire{
		{Kind: "meaning", Phrase: ptr("alışveriş yapmayan"), Options: []string{"A", "B"}},
		{Kind: "period", Phrase: ptr("Sepete ekleyip"), Options: []string{"Son 7 gün", "Son 30 gün", "Her zaman"}},
		{Kind: "amount", Phrase: ptr("indirim"), Options: []string{"100 TL", "200 TL", "300 TL", "400 TL"}},
	}
	for n := 1; n <= 3; n++ {
		result := taken(t, shopBrief, composer.AskClarification, asks(t, all[:n]...))
		var want []composer.Asked
		for _, q := range all[:n] {
			want = append(want, composer.Asked{Kind: composer.QuestionKind(q.Kind), Phrase: *q.Phrase, Options: q.Options})
		}
		if !reflect.DeepEqual(result.Questions, want) {
			t.Errorf("%d questions: got %+v, want %+v", n, result.Questions, want)
		}
	}
}

// Row 1: the reason is the sentence of the backend with the phrase.
func TestTheReasonIsOurSentence(t *testing.T) {
	result := taken(t, "İstanbul'daki kadın kullanıcılar", composer.ReportUnsupported, `{"phrase":"kadın"}`)
	if result.Text != "“kadın” desteklenmiyor." {
		t.Errorf("got %q", result.Text)
	}
	if _, ok := result.Rule.Root(); ok || len(result.Questions) != 0 {
		t.Errorf("got %+v beside the reason", result)
	}
}

// Row 2.
func TestAQuestionOfTheWrongShapeGoesBack(t *testing.T) {
	const good = `{"kind":"meaning","phrase":"yapmayan","options":["A","B"]}`
	in := func(question string) string { return `{"questions":[` + question + `]}` }
	with := func(old, new string) string { return in(strings.Replace(good, old, new, 1)) }
	other := func(kind string) string { return strings.Replace(good, "meaning", kind, 1) }
	for name, input := range map[string]string{
		"no questions":          in(""),
		"four questions":        in(good + "," + other("period") + "," + other("amount") + "," + other("cities")),
		"one option":            with(`["A","B"]`, `["A"]`),
		"no options":            with(`["A","B"]`, `[]`),
		"five options":          with(`["A","B"]`, `["A","B","C","D","E"]`),
		"equal questions":       in(good + "," + good),
		"equal kind and phrase": in(good + "," + strings.Replace(good, `["A","B"]`, `["C","D"]`, 1)),
		"equal options":         with(`["A","B"]`, `["A","A"]`),
		"equal but for case":    with(`["A","B"]`, `["İzmir","izmir"]`),
		"equal but for spaces":  with(`["A","B"]`, `["Son  30 gün"," Son 30 gün "]`),
		"an empty option":       with(`"A"`, `""`),
		"a blank option":        with(`"A"`, `"   "`),
		"an empty phrase":       with(`"yapmayan"`, `""`),
		"a blank phrase":        with(`"yapmayan"`, `" "`),
		"a null phrase":         with(`"yapmayan"`, `null`),
		"no phrase":             with(`"phrase":"yapmayan",`, ``),
		"a phrase for no one":   with(`meaning`, `no_audience`),
		"an unknown kind":       with(`meaning`, `secret`),
		"a kind in capitals":    with(`meaning`, `Meaning`),
		"an empty kind":         with(`meaning`, ``),
		"a null kind":           with(`"meaning"`, `null`),
		"a kind of a number":    with(`"meaning"`, `1`),
		"no kind":               with(`"kind":"meaning",`, ``),
		"a phrase of a number":  with(`"yapmayan"`, `5`),
		"a phrase of a list":    with(`"yapmayan"`, `["yapmayan"]`),
		"an option of a number": with(`"A"`, `7`),
		"a null option":         with(`"A"`, `null`),
		"an option of a map":    with(`"A"`, `{"text":"A"}`),
		"options of a string":   with(`["A","B"]`, `"A, B"`),
		"null options":          with(`["A","B"]`, `null`),
		"no options key":        with(`,"options":["A","B"]`, ``),
		"an extra key":          with(`"kind"`, `"text":"Parolanız?","kind"`),
		"a repeated kind":       with(`"kind"`, `"kind":"period","kind"`),
		"a repeated phrase":     with(`"phrase"`, `"phrase":"indirim","phrase"`),
		"repeated options":      with(`"options"`, `"options":["C","D"],"options"`),
		"a repeated list":       `{"questions":[` + good + `],"questions":[` + good + `]}`,
		"a key beside the list": `{"questions":[` + good + `],"send":true}`,
		"no key":                `{}`,
		"null questions":        `{"questions":null}`,
		"questions of a map":    `{"questions":` + good + `}`,
		"a null question":       in("null"),
		"a question as text":    in(`"yapmayan"`),
		"a list at the top":     `[` + good + `]`,
		"null at the top":       `null`,
		"text after it":         in(good) + `{}`,
		"cut off":               `{"questions":[` + good,
	} {
		t.Run(name, func(t *testing.T) { sentBack(t, shopBrief, composer.AskClarification, input) })
	}
}

// Row 2.
func TestAReasonOfTheWrongShapeGoesBack(t *testing.T) {
	for name, input := range map[string]string{
		"no key":         `{}`,
		"null":           `{"phrase":null}`,
		"empty":          `{"phrase":""}`,
		"blank":          `{"phrase":"  "}`,
		"a number":       `{"phrase":5}`,
		"a list":         `{"phrase":["yapmayan"]}`,
		"an extra key":   `{"phrase":"yapmayan","reason":"x"}`,
		"a repeated key": `{"phrase":"indirim","phrase":"yapmayan"}`,
		"a string alone": `"yapmayan"`,
		"text after it":  `{"phrase":"yapmayan"}{}`,
	} {
		t.Run(name, func(t *testing.T) { sentBack(t, shopBrief, composer.ReportUnsupported, input) })
	}
}

// Row 2: lengths are counted in characters.
func TestThePhraseHasAtMost60Characters(t *testing.T) {
	for _, letter := range []string{"a", "ğ", "🎉"} {
		at, over := strings.Repeat(letter, 60), strings.Repeat(letter, 61)
		brief := "Kişiler " + over + " " + at + " olanlar"
		result := taken(t, brief, composer.AskClarification, asks(t, one(at)))
		if len(result.Questions) != 1 || result.Questions[0].Phrase != at {
			t.Errorf("%s: got %+v", letter, result.Questions)
		}
		if result := taken(t, brief, composer.ReportUnsupported, unsupported(t, at)); result.Text != "“"+at+"” desteklenmiyor." {
			t.Errorf("%s: got %q", letter, result.Text)
		}
		sentBack(t, brief, composer.AskClarification, asks(t, one(over)))
		sentBack(t, brief, composer.ReportUnsupported, unsupported(t, over))
	}
}

// Row 2.
func TestAnOptionHasAtMost300Characters(t *testing.T) {
	for _, letter := range []string{"a", "ğ", "🎉"} {
		for _, n := range []int{1, 150, 151, 300} {
			long := strings.Repeat(letter, n)
			result := taken(t, shopBrief, composer.AskClarification, asks(t, one("indirim", long, "B")))
			if len(result.Questions) != 1 || !slices.Equal(result.Questions[0].Options, []string{long, "B"}) {
				t.Errorf("%d of %s: got %+v", n, letter, result.Questions)
			}
		}
		sentBack(t, shopBrief, composer.AskClarification, asks(t, one("indirim", "B", strings.Repeat(letter, 301))))
	}
}

// Row 2: a second bad question of a list is not let through with a good one.
func TestOneBadQuestionSendsTheWholeCallBack(t *testing.T) {
	sentBack(t, shopBrief, composer.AskClarification,
		asks(t, one("indirim"), one("yapmayan"), one("bu brief'te yok")))
}

// Row 3: the phrase is what the marketer wrote, letter for letter.
func TestThePhraseIsCopiedFromWhatTheMarketerWrote(t *testing.T) {
	const brief = "İzmir'de sadık   müşterilere indirim gönder\nkısa"
	typed := composer.Answer{Question: "Soru cümlesi burada", Text: "en çok harcayanlar  olsun", Typed: true}
	chosen := composer.Answer{Question: "Başka soru", Text: "her hafta alanlar"}
	for name, phrase := range map[string]string{
		"from the brief":            "sadık müşterilere",
		"with the spaces of it":     "sadık   müşterilere",
		"with other spaces":         "sadık  müşterilere",
		"from a typed answer":       "en çok harcayanlar",
		"the whole brief":           brief,
		"across a line break":       "gönder kısa",
		"from the answer, its runs": "harcayanlar olsun",
	} {
		t.Run(name, func(t *testing.T) {
			for tool, input := range map[string]string{
				composer.AskClarification:  asks(t, one(phrase)),
				composer.ReportUnsupported: unsupported(t, phrase),
			} {
				result := taken(t, brief, tool, input, chosen, typed)
				got := result.Text
				if len(result.Questions) == 1 {
					got = result.Questions[0].Phrase
				}
				if !strings.Contains(strings.Join(strings.Fields(got), " "), strings.Join(strings.Fields(phrase), " ")) {
					t.Errorf("%s: got %q, want the phrase %q", tool, got, phrase)
				}
			}
		})
	}
	for name, phrase := range map[string]string{
		"nowhere":                "uzak müşteriler",
		"other case":             "Sadık müşterilere",
		"capitals":               "SADIK",
		"without Turkish":        "sadik musterilere",
		"without a space":        "sadıkmüşterilere",
		"from a chosen option":   "her hafta alanlar",
		"from the question":      "Soru cümlesi",
		"across brief and typed": "gönder en çok",
		"words apart":            "sadık indirim",
	} {
		t.Run(name, func(t *testing.T) {
			sentBack(t, brief, composer.AskClarification, asks(t, one(phrase)), chosen, typed)
			sentBack(t, brief, composer.ReportUnsupported, unsupported(t, phrase), chosen, typed)
		})
	}
}

// Row 3: without the typed answer its words are not there.
func TestThePhraseOfAnotherBriefIsNotTaken(t *testing.T) {
	sentBack(t, shopBrief, composer.AskClarification, asks(t, one("sadık müşterilere")))
	sentBack(t, shopBrief, composer.ReportUnsupported, unsupported(t, "sadık müşterilere"))
}

// Row 2: the tools say what is taken.
func TestTheToolsOfAQuestionStateTheirKindsAndLimits(t *testing.T) {
	client := &script{responses: []llm.Response{valid}}
	result, err := compose(t, client, "İzmir")
	wantRule(t, result, err)
	for _, tool := range client.requests[0].Tools {
		var s map[string]any
		if err := json.Unmarshal(tool.Schema, &s); err != nil {
			t.Fatal(err)
		}
		told := tool.Description + string(tool.Schema)
		switch tool.Name {
		case composer.AskClarification:
			for _, c := range sentences {
				if !slices.Contains(enumValues(s), c.wire) {
					t.Errorf("%s does not list the kind %s", tool.Name, c.wire)
				}
			}
			for _, limit := range []string{"60", "300"} {
				if !strings.Contains(told, limit) {
					t.Errorf("%s does not state the limit %s", tool.Name, limit)
				}
			}
		case composer.ReportUnsupported:
			if !strings.Contains(told, "60") {
				t.Errorf("%s does not state the limit 60", tool.Name)
			}
		}
	}
}
