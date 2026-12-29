package main

const (
	questionFile = "internal/composer/ask.go"
	secretFile   = "internal/composer/secret.go"
	settingsFile = "internal/composer/settings.go"
	clarifyFile  = "internal/composer/clarify.go"
	roundsFile   = "internal/db/clarification.go"
	roundsSQL    = "internal/db/migrations/010_clarifications.sql"
	answersFile  = "internal/httpapi/answers.go"
	maskFile     = "internal/httpapi/secret.go"
)

// listedClarify are the hand written faults of the questions to the marketer and
// of what their answers may do.
var listedClarify = []mutant{
	// What the LLM may show the marketer.
	{"a question with a direction mark", questionFile, "unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp,\n\t\t\tunicode.Bidi_Control,", "unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp,"},
	{"a phrase with a link", questionFile, "content.HasLink(plainDots(s))", `content.HasLink("")`},
	{"a disguised link in brackets", questionFile, `bracketedDot.ReplaceAllString(s, ".")`, "s"},
	{"a spoken link", questionFile, "return spokenDot.ReplaceAllString(", "return bracketedDot.ReplaceAllString("},
	{"a question asks for a secret", questionFile, "case asksSecret(s):", "case false:"},
	{"a phrase with a letter of another alphabet", questionFile, "unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r)", "false"},
	{"a phrase cut at its start", questionFile, "(at == 0 || !inWord(before))", "(at == 0 || before != 0)"},
	{"a phrase cut at its end", questionFile, "(size == 0 || !inWord(after))", "(size == 0 || after != 0)"},
	{"only the first place of a phrase counts", questionFile, "from = at + first", "from = at + first + len(text)*0; return false"},
	{"a phrase from nowhere", questionFile, "if !slices.ContainsFunc(texts, func(text string) bool { return quotes(oneSpace(text), s) }) {", "if false {"},
	{"four questions at once", questionFile, "maxQuestions = 3", "maxQuestions = 4"},
	{"five options", questionFile, "maxOptions   = 4", "maxOptions   = 5"},
	{"a question with one option", questionFile, "len(options) < 2", "len(options) < 1"},
	{"a phrase of 61 characters", questionFile, "maxPhrase    = 60", "maxPhrase    = 61"},
	{"an option of 301 characters", questionFile, "maxOption    = 300", "maxOption    = 301"},
	{"the same question twice", questionFile, "if seen[same] {\n\t\t\t\twrong", "if false {\n\t\t\t\twrong"},
	{"the same option twice", questionFile, "if seen[same] {\n\t\t\treturn", "if false {\n\t\t\treturn"},
	{"a secret spelled out", secretFile, "return spelled ||", "return"},

	// What the brief says about the texts.
	{"a channel that does not exist", settingsFile, "\t\t\t\tok = false", "\t\t\t\tok = true"},
	{"another language", settingsFile, `|| language != "tr" {`, `{`},
	{"a tone the marketer did not write", settingsFile, "if wrong != \"\" {", "if false {"},

	// What an answer is.
	{"an option counts as the words of the marketer", clarifyFile, "if a.Typed {\n\t\t\ttexts", "if true {\n\t\t\ttexts"},
	{"numbers arise between brief and answer", clarifyFile, `"\n;\n"`, `" "`},
	{"the LLM is told that an option was typed", clarifyFile, `source := "option chosen by the marketer"`, `source := "typed by the marketer"`},
	{"the texts are checked against the brief alone", writeFile, "Source(brief, answers...)", "Source(brief)"},
	{"the texts do not know the answers", writeFile, "addClarifications(message, answers)", "addClarifications(message, nil)"},
	{"the rule does not know the answers", "internal/composer/loop.go", "addClarifications(message, answers)", "addClarifications(message, nil)"},

	// Answers in the database.
	{"answers given are replaced", roundsFile, "AND round = $2 AND answers IS NULL", "AND round = $2"},
	{"answers of any campaign", roundsFile, "FROM clarifications q WHERE q.campaign_id = campaigns.id)", "FROM clarifications q)"},
	{"an answer does not start a new attempt", roundsFile, "unanswered = false, attempt = attempt + 1,", "unanswered = false,"},
	{"a round stays open after its answer", roundsFile, "message = '', unanswered = false,", "message = '',"},
	{"the attempt after an answer ends too early", roundsFile, "interval '70 seconds'", "interval '60 seconds'"},
	{"an answer comes back without itself", roundsFile, "claimed.Rounds[len(claimed.Rounds)-1].Answers = answers", "_ = answers"},
	{"other answers count as the same", roundsFile, "asked.Answers != nil && slices.Equal(asked.Answers, answers)", "asked.Answers != nil"},
	{"an option that does not exist", roundsFile, "a.Option > len(questions[i].Options)", "a.Option > len(questions[i].Options)+1"},
	{"an answer is missing", roundsFile, "len(answers) != len(questions)", "len(answers) > len(questions)"},
	{"a third round", roundsFile, "const MaxRounds = 2", "const MaxRounds = 3"},
	{"questions of an old attempt", roundsFile, "AND attempt = $2 AND state = 'preparing'", "AND $2 = $2 AND state = 'preparing'"},
	{"questions after the end of the attempt", roundsFile, "AND attempt_ends_at > now()", ""},
	{"an open question is tried again", "internal/db/campaigns.go", "AND NOT unanswered", ""},
	{"a brief to rewrite is tried again", "internal/db/campaigns.go", "state NOT IN ('ready', 'rewrite')", "state <> 'ready'"},
	{"the named channels are dropped", "internal/db/campaigns.go", "on = *o.Channels", "_ = *o.Channels"},
	{"a question can be changed", roundsSQL, "ROW(NEW.campaign_id, NEW.round, NEW.questions)", "ROW(OLD.campaign_id, OLD.round, OLD.questions)"},
	{"an answer can be changed", roundsSQL, "IF OLD.answers IS NOT NULL\n        OR", "IF"},

	// Answers over HTTP.
	{"an API key or a card number in an answer is stored", maskFile, "return len(secrets(text)) > 0", "return false"},
	{"a brief is stored with its keys and cards", "internal/httpapi/campaigns.go", "return masked(body.Brief), 0", "return body.Brief, 0"},
	{"an API key is stored", maskFile, "add(from, to, keyMask)", "_ = keyMask"},
	{"a card number is stored", maskFile, "len(number) >= 13 && luhn(number)", "false"},
	{"a card number of 13 digits is stored", maskFile, "len(number) >= 13", "len(number) >= 14"},
	{"dates count as a card", maskFile, "[]*regexp.Regexp{date, amount}", "[]*regexp.Regexp{amount}"},
	{"amounts count as a card", maskFile, "[]*regexp.Regexp{date, amount}", "[]*regexp.Regexp{date}"},
	{"a list of days counts as a card", maskFile, "(plain || cardShape.MatchString(strings.Join(shape, \" \")))", "(plain || true)"},
	{"a card with commas is stored", maskFile, "(plain || cardShape.MatchString(strings.Join(shape, \" \")))", "plain"},
	{"a hidden character hides a card", maskFile, "if unicode.Is(unicode.Cf, r) {", "if unicode.Is(unicode.Cf, r) && false {"},
	{"a card in wide digits is stored", maskFile, "if r >= '０' && r <= '９' {", "if false {"},
	{"only the first secret is masked", maskFile, "for _, s := range secrets(text) {", "for _, s := range secrets(text)[:min(1, len(secrets(text)))] {"},
	{"a link is taken for a key", maskFile, "(?:^|[^\\p{L}\\p{N}])(sk-", "()(sk-"},
	{"a card with dots is stored", maskFile, `(?:(?:[\s\p{Zs}\p{Pd}./_]+|[^\p{L}\p{N}]{1,3})[0-9]+)*`, `(?:[\s\p{Zs}\p{Pd}]+[0-9]+)*`},
	{"501 characters", answersFile, "maxAnswer = 500", "maxAnswer = 501"},
	{"an answer that shows nothing", answersFile, "case !visible.Any(text):", "case visible.Any(text) && false:"},
	{"an option is shown as typed", answersFile, "Typed: a.Option == 0}", "Typed: true}"},
	{"the wrong option", answersFile, "q.Options[a.Option-1]", "q.Options[len(q.Options)-a.Option]"},
	{"a default is not marked", answersFile, `Default: c.Stated.Tone == ""`, "Default: false"},
	{"one named channel counts as the default", answersFile, "Default: !c.Stated.Channels && c.Channels.SMS && c.Channels.Email", "Default: !c.Stated.Channels || c.Channels.SMS"},
	{"the same answers start again", answersFile, "case !started:", "case !started && false:"},
	{"the attempt does not get the answers", "internal/httpapi/jobs.go", "answersOf(campaign.Rounds)...)", ")"},
	{"the text call does not get the answers", "internal/httpapi/content.go", "campaign.Channels, answersOf(campaign.Rounds)...)", "campaign.Channels)"},
	{"the warnings do not know the answers", "internal/httpapi/content.go", "composer.Source(c.Brief, answersOf(c.Rounds)...)", "c.Brief"},
}
