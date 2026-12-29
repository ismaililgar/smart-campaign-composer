package main

const (
	mockRead    = "internal/mockllm/recognize.go"
	mockWords   = "internal/mockllm/words.go"
	mockAsk     = "internal/mockllm/questions.go"
	mockAnswers = "internal/mockllm/answers.go"
	mockCond    = "internal/mockllm/conditions.go"
	mockPlaces  = "internal/mockllm/places.go"
	mockApart   = "internal/mockllm/apart.go"
	mockAside   = "internal/mockllm/aside.go"
	mockWrite   = "internal/mockllm/write.go"
)

// listedMock are the hand written faults with which the mock would guess who is
// meant.
var listedMock = []mutant{
	{"a word that may say who is meant is asked about", mockRead, "if s.decides(i) {\n\t\t\treturn llm.Response{}, llm.NotRecognized{Word: s.quote(i, i)}", "if false {\n\t\t\treturn llm.Response{}, llm.NotRecognized{Word: s.quote(i, i)}"},
	{"an unknown word is dropped", mockRead, "if len(unknown) > 0 {\n\t\tunderstood", "if false {\n\t\tunderstood"},
	{"gender and age are dropped", mockRead, "if unsupportedWord.MatchString(word) {", "if unsupportedWord.MatchString(word) && false {"},
	{"an audience in quotation marks is dropped", mockRead, "if word, may := quoteOfPeople(s); may {", "if word, may := quoteOfPeople(s); may && false {"},
	{"two lists are taken for their overlap", mockRead, "saidOnce || !consistent || several ||", "saidOnce || !consistent || several && false ||"},
	{"a brief without an audience goes to everyone", mockRead, "several || !audience ||", "several || !audience && false ||"},
	{"left in the cart does not ask whether it was bought", mockRead, "if !said {", "if !said && false {"},
	{"did not shop beside a cart is not asked", mockRead, `case field == "purchased" && c.noPeriod && carts > 0`, `case field == "purchased" && c.noPeriod && carts > 9`},
	{"a missing period is not asked", mockRead, "case c.noPeriod:\n", "case false:\n"},
	{"a total does not ask for its period", mockRead, "case total && !has && shared > 0:", "case false && total && !has && shared > 0:"},
	{"a word that changes the audience is let through", mockRead, `case stop != "":`, `case stop == "§":`},
	{"more than three questions", mockRead, "case len(still) > maxQuestions && len(unknown) > 0:", "case false:"},

	{"never ordered beside a purchase selects nobody", mockRead, "!ok || contradicts(all) {", "!ok {"},
	{"never ordered beside a sum is no contradiction", mockRead, `return operator == "gt" ||`, `return operator == "none" ||`},
	{"never ordered beside a lower limit is no contradiction", mockRead, `(operator == "gte" || operator == "eq") &&`, `operator == "eq" &&`},
	{"never ordered beside an exact sum is no contradiction", mockRead, `(operator == "gte" || operator == "eq") &&`, `operator == "gte" &&`},
	{"never ordered beside an upper limit is a contradiction", mockRead, `return operator == "gt" ||`, `return operator != "" ||`},

	{"an answer about other people gives the period", mockAnswers, `if re := done[field]; re != nil && c.values["operator"] == "in_last_days" {`, `for _, re := range done {`},
	{"an answer about those who did gives the period of those who did not", mockAnswers, `re != nil && c.values["operator"] == "in_last_days" {`, `re != nil {`},
	{"every new year is a greeting", mockWords, "`yeni yil (?:kutlama|mesaj|tebrig|indirim|kampanya|hediye)(?:i|si)|", "`yeni yil|"},
	{"a close tone changes nothing", mockWrite, "near = closeTone.MatchString(tone)", "near = false && closeTone.MatchString(tone)"},
	{"a formal tone says sen", mockWrite, " && !formalTone.MatchString(tone)", ""},
	{"people without a cart are reminded of one", mockWrite, `c.values["field"] == "cart_added" && c.values["operator"] == "in_last_days"`, `c.values["field"] == "cart_added"`},
	{"the sentence for the occasion makes the SMS too long", mockWrite, "if longestSMS(whole) > content.MaxSMS ||", "if false ||"},
	{"the sentence for the occasion pushes the link out", mockWrite, "!strings.Contains(whole, link) && strings.Contains(short, link)", "false"},

	{"the options of the meaning are swapped", mockAsk, "if i == 0 {\n\t\t\t\tnotWithin(days)", "if i == 1 {\n\t\t\t\tnotWithin(days)"},
	{"the options of a shared period are swapped", mockAsk, "if i == 0 {\n\t\t\t\tshare(days)", "if i == 1 {\n\t\t\t\tshare(days)"},
	{"the options of a word are swapped", mockAsk, "if i == 1 {\n\t\t\t\tchanges()", "if i == 0 {\n\t\t\t\tchanges()"},
	{"the wrong period of an option", mockAsk, `c.values["last_days"] = periodOptions[i]`, `c.values["last_days"] = periodOptions[0]`},

	{"an answer may hold more than an answer", mockAnswers, "regexp.MustCompile(`^(?:` + body + `)$`)", "regexp.MustCompile(`(?:` + body + `)`)"},
	{"an answer to another question counts", mockAnswers, "if a.Question != sentence {", "if a.Question != sentence && false {"},

	{"did not is read as did", mockCond, `operator = "not_in_last_days"`, `operator = "in_last_days"`},
	{"never ordered is read as ordered", mockCond, `{never, "eq", 0}`, `{never, "gte", 1}`},
	{"older members are read as new ones", mockCond, "s.take(olderPattern, \"#\") {\n\t\tc := newCondition(m, \"registered\", \"not_in_last_days\")", "s.take(olderPattern, \"#\") {\n\t\tc := newCondition(m, \"registered\", \"in_last_days\")"},
	{"more than is read as at least", mockCond, `"fazla": "gt"`, `"fazla": "gte"`},
	{"less than is read as at most", mockCond, `"az": "lt"`, `"az": "lte"`},
	{"excluded cities are the audience", mockPlaces, `operator = "not_in"`, `operator = "in"`},
	{"negatives do not stop the brief", mockWords, ".+(?:may|mey|mam|mem)(?:an|en|is|us|ip|ali|eli|in).*|.+(?:madan", ".+(?:madan"},
	{"the days of the offer become the period", mockApart, "offerWord.MatchString(w.f)", "offerWord.MatchString(w.f) && false"},
	{"a period apart is given to one of two conditions", mockApart, "if len(lacking) != 1 {", "if len(lacking) == 0 {"},
	{"who has a coupon is dropped", mockAside, `s.is(i+1, []string{"olan", "olmayan"})`, `s.is(i+1, []string{})`},
	{"kampanya müşterileri are everyone", mockAside, "theirPeople.MatchString(s.words[i+1].f) &&", "theirPeople.MatchString(s.words[i+1].f) && false &&"},
	{"those to leave out are asked about", mockWords, "`atla.*|ele(?:yin|yelim|yip)?|sil(?:in|elim|ip)?|es|ilk|kez|defa|muaf|dahil|talimat.*", "`talimat.*"},
	{"a quote before the people is dropped", mockRead, "audienceNoun.MatchString(s.words[i].f) {\n\t\t\treturn s.quote(m.first, m.last), true", "false {\n\t\t\treturn s.quote(m.first, m.last), true"},
	{"only one channel is read", mockWords, `set.channels = append(set.channels, "email")`, `_ = set`},
}
