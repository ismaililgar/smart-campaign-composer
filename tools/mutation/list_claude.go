package main

const (
	claudeFile      = "internal/claude/claude.go"
	answerFile      = "internal/claude/answer.go"
	placesFile      = "internal/httpapi/places.go"
	recordFile      = "internal/httpapi/record.go"
	jobsFile        = "internal/httpapi/jobs.go"
	failuresFile    = "internal/httpapi/failures.go"
	differencesFile = "internal/composer/differences.go"
	callsFile       = "internal/db/calls.go"
)

// listedClaude are the faults of the real client, of the places for its work, of
// the records of its calls and of the comparison of brief and rule.
var listedClaude = []mutant{
	// Only a whole answer counts.
	{"an answer counts at its stop reason", answerFile, "\t\ta.stopped = true\n", "\t\ta.stopped, a.done = true, true\n"},
	{"the end of a message counts without a stop reason", answerFile, "if !a.stopped {", "if false {"},
	{"an answer at the limit of tokens counts", answerFile, `case "tool_use", "end_turn":`, `case "tool_use", "end_turn", "max_tokens":`},
	{"a refusal is a broken answer", answerFile, `return &failure{llm.Refused, "stop reason refusal"}`, `return broken("stop reason refusal")`},
	{"half the input of a call is taken", answerFile, "!json.Valid(input) || ", ""},
	{"a message ends with an open block", answerFile, "if !a.started || a.stopped || a.open {", "if !a.started || a.stopped {"},
	{"an unknown delta is skipped", answerFile, `return broken("a delta that does not fit its block")`, "return nil"},
	{"the tokens of the end are not counted", answerFile, "\t\te.Usage.addTo(&a.usage)\n", ""},
	{"the thinking is shown as text", answerFile, "b.Thinking += e.Delta.Thinking", "b.Thinking += e.Delta.Thinking\n\t\t\tif a.piece != nil {\n\t\t\t\ta.piece(e.Delta.Thinking)\n\t\t\t}"},

	// The request and its errors.
	{"the environment changes the client", claudeFile, "\t\toption.WithoutEnvironmentDefaults(),\n", ""},
	{"a redirect is followed", claudeFile, "return http.ErrUseLastResponse", "return nil"},
	{"a tool is not strict", claudeFile, "anthropic.Bool(true)", "anthropic.Bool(false)"},
	{"another effort", claudeFile, "OutputConfigEffortMedium", "OutputConfigEffortHigh"},
	{"the end of the context is not seen", claudeFile, "failed == nil && ctx.Err() == nil && stream.Next()", "failed == nil && stream.Next()"},
	{"a wrong key is a busy API", claudeFile, "case status >= 400 && status <= 404,", "case status == 400,"},
	{"a spending limit is a busy API", claudeFile, "status == 429 && apiError.ErrorCode() == anthropic.ErrorCodeEnforcedSpendLimitReached:", "false:"},
	{"an API that is overloaded is broken", claudeFile, "|| status >= 500:", "|| status == 500:"},
	{"a word from outside goes into the log", claudeFile, "if !form.MatchString(s) {", "if false {"},

	// At most five at once.
	{"six places", placesFile, "const maxWork = 5 ", "const maxWork = 6 "},
	{"requests that store their work are not counted", placesFile, "p.starting+p.running < p.limit", "p.running < p.limit"},
	{"a place is not given back by the work", placesFile, "func() { defer free(); j.run() }", "func() { _ = free; j.run() }"},
	{"a place is not given back without work", placesFile, "\t\t\tc.places.count(-1, 0)\n", ""},
	{"the first text runs outside the place of its segment", jobsFile, "\t\tc.firstContent(campaign)", "\t\tc.background(func() { c.firstContent(campaign) }, func() {})"},
	{"a place is not given back at the end of the process", placesFile, "func() { defer free(); j.cut() }", "func() { _ = free; j.run() }"},
	{"no place hides the state of a campaign", placesFile, "err = check(); isAnswer(err)", "err = errFull; isAnswer(err)"},
	{"a wait that ends is many campaigns", placesFile, "return ctx.Err()", "return errFull"},
	{"a failed read without a place is a failed write", placesFile, "\treturn err == nil\n}", "\treturn true\n}"},
	{"a try without a place is not looked at", "internal/httpapi/campaigns.go", "if err := c.store.CheckAttempt(ctx, n); err != nil {", "if err := c.store.CheckAttempt(ctx, n); err != nil && false {"},
	{"a new text without a place is not looked at", "internal/httpapi/content.go", "if err := c.store.CheckContent(ctx, n, body.Version); err != nil {", "if err := c.store.CheckContent(ctx, n, body.Version); err != nil && false {"},

	// The records.
	{"a call that failed costs nothing", recordFile, "call.Usage = failed.Usage", "_ = failed.Usage"},
	{"the record ends with the attempt", recordFile, "context.WithoutCancel(ctx), recordLimit", "ctx, recordLimit"},
	{"a record may hang", recordFile, "const recordLimit = 2 * time.Second", "const recordLimit = 20 * time.Second"},
	{"a call is recorded without the model", callsFile, "c.Attempt, s.Model,", `c.Attempt, "",`},
	{"input and output are swapped", callsFile, "c.Usage.Input, c.Usage.Output,", "c.Usage.Output, c.Usage.Input,"},
	{"a failed text takes the name of the model", textsFile, "content_by = CASE WHEN $3::text = '' THEN $7 ELSE content_by END", "content_by = $7::text"},
	{"a segment without a name", "internal/db/campaigns.go", "\t\tby = s.Model\n", "\t\t_ = by\n"},

	// What a failure says and writes.
	{"a panic writes its value into the log", jobsFile, `fmt.Sprintf("a value of type %T", value)`, `fmt.Sprintf("a value of type %T: %v", value, value)`},
	{"the kind of a failure is lost", jobsFile, "Message: string(failureKind(err))", `Message: ""`},
	{"no failure has a kind", failuresFile, "return failed.Kind", `return ""`},

	// Brief against rule.
	{"a dropped city is not seen", differencesFile, "all = append(all, Difference{CityNotInRule, city})", "_ = city"},
	{"an invented city is not seen", differencesFile, "all = append(all, Difference{CityNotInBrief, city})", "_ = city"},
	{"a reversed city is not seen", differencesFile, "all = append(all, Difference{CityReversed, city})", "_ = city"},
	{"invented days are not seen", differencesFile, "all = append(all, Difference{DaysNotInBrief, strconv.Itoa(n)})", "_ = n"},
	{"a city of an option counts as invented", differencesFile, "inOptions := citiesOf(known)", "inOptions := citiesOf(stated)"},
	{"a month has 30 days alone", differencesFile, `"ay": {28, 31}`, `"ay": {30, 30}`},
	{"not in is read as in", differencesFile, "if n.Operator == segment.NotIn {", "if false {"},
	{"the page does not say it", "internal/httpapi/content.go", "Differences: differencesOf(c)", "Differences: []string{}"},
}
