package main

const (
	checkFile    = "internal/content/check.go"
	piecesFile   = "internal/content/pieces.go"
	numbersFile  = "internal/content/numbers.go"
	warningsFile = "internal/content/warnings.go"
	writeFile    = "internal/composer/content.go"
	textsFile    = "internal/db/content.go"
	approvalFile = "internal/db/approval.go"
	approvalSQL  = "internal/db/migrations/006_content_approval.sql"
)

// listedContent are the faults of the texts of a campaign and of its approval.
var listedContent = []mutant{
	// What a text may hold: one for each code.
	{"a text for a channel that is off", checkFile, `if f.text != "" {`, `if false {`},
	{"an empty text", checkFile, "case !visible.Any(f.text):", "case !visible.Any(f.text) && false:"},
	{"a text of any size", checkFile, "> MaxTemplate:", "> MaxTemplate+1:"},
	{"a control character", checkFile, "unicode.In(r, unicode.Cc, unicode.Cf)", "unicode.In(r, unicode.Cf)"},
	{"a format character", checkFile, "unicode.In(r, unicode.Cc, unicode.Cf)", "unicode.In(r, unicode.Cc)"},
	{"a line break outside the body", checkFile, "if body && (r", "if (r"},
	{"an unknown variable", checkFile, `add("variable", piece)`, `_ = piece`},
	{"a link that is not in the brief", checkFile, `add("link", link)`, `_ = link`},
	{"a link made with a variable", checkFile, "rest := marked.Replace(text)", `rest := strings.NewReplacer("{{first_name}}", " ", "{{last_name}}", " ", "{{city}}", " ").Replace(text)`},
	{"a code that is not in the brief", checkFile, `add("code", code)`, `_ = code`},
	{"a number that is not in the brief", checkFile, `add("number", n.written)`, `_ = n`},
	{"a number of another kind", checkFile, `b.value == n.value && (`, `b.value == n.value && (true || `},
	{"a mixed code is no code", piecesFile, "hasLetter.MatchString(w.text) && hasDigit.MatchString(w.text) &&", "false && hasDigit.MatchString(w.text) &&"},
	{"any part of a link is enough", piecesFile, "return link == other ||", "return strings.HasPrefix(link, other) ||"},
	{"hundreds in words are lost", numbersFile, "part = max(part, 1) * 100", "part = 100"},
	{"thousands in words are lost", numbersFile, "total += max(part, 1) * thousands[w]", "total += thousands[w]"},
	{"a number of a condition is not named", warningsFile, "return uses > 0 && written <= uses", "return false"},
	{"a number that is also promised is named", warningsFile, "return uses > 0 && written <= uses", "return uses > 0"},
	{"a promise is not named", warningsFile, "if strings.Contains(lowered, low[m[2]:m[3]]) {", "if lowered != \"\" || strings.Contains(lowered, low[m[2]:m[3]]) {"},

	// The content call.
	{"a bad answer is final", writeFile, "for range 2 {", "for range 1 {"},
	{"three calls", writeFile, "for range 2 {", "for range 3 {"},
	{"the texts are not checked", writeFile, "problems = content.Check(texts, on, brief)", "_ = brief"},
	{"a late answer is taken", writeFile, "err = ctx.Err() // an answer after the time limit is not taken", "err = nil"},

	// One production at a time, and versions.
	{"a claim does not look at the version", textsFile, "id = $1 AND version = $2 AND", "id = $1 AND $2::int > 0 AND"},
	{"a claim does not look at the segment", textsFile, "AND state = 'ready' AND approved_at", "AND approved_at"},
	{"two productions at once", textsFile, "\tAND (content_ends_at IS NULL OR content_ends_at <= now())`", "`"},
	{"a claim keeps the version", textsFile, "SET version = version + 1, content_attempt", "SET version = version, content_attempt"},
	{"a result keeps the version", textsFile, "SET version = version + 1, content_ends_at", "SET version = version, content_ends_at"},
	{"a channel keeps the version", textsFile, "SET version = version + 1, sms_on", "SET version = version, sms_on"},
	{"a late result is taken", textsFile, "AND content_attempt = $2 AND content_ends_at > now() AND approved_at IS NULL`,\n\t\tid, attempt, problem", "AND content_attempt = $2 AND approved_at IS NULL`,\n\t\tid, attempt, problem"},
	{"the result of another attempt is taken", textsFile, "WHERE id = $1 AND content_attempt = $2 AND content_ends_at > now() AND approved_at IS NULL`,\n\t\tid, attempt, problem", "WHERE id = $1 AND $2::int > 0 AND content_ends_at > now() AND approved_at IS NULL`,\n\t\tid, attempt, problem"},
	{"a failure wipes the text", textsFile, "sms_text = CASE WHEN $3::text = '' THEN $4 ELSE sms_text END", "sms_text = $4"},
	{"both channels off", textsFile, "if !on.SMS && !on.Email {", "if false {"},

	// The approval.
	{"an SMS without permission", approvalFile, "b.arg(c.Channels.SMS) + `::boolean AND ` + smsAllowed", "b.arg(c.Channels.SMS) + `::boolean`"},
	{"an email without permission", approvalFile, "b.arg(c.Channels.Email) + `::boolean AND ` + emailAllowed", "b.arg(c.Channels.Email) + `::boolean`"},
	{"permissions swapped", approvalFile, "::boolean AND ` + smsAllowed", "::boolean AND ` + emailAllowed"},
	{"an SMS although the channel is off", approvalFile, "b.arg(c.Channels.SMS)", "b.arg(true || c.Channels.SMS)"},
	{"an email although the channel is off", approvalFile, "b.arg(c.Channels.Email)", "b.arg(true || c.Channels.Email)"},
	{"people outside the segment", approvalFile, "WHERE m.allowed AND ` + matched, b.args, nil", "WHERE m.allowed OR ` + matched, b.args, nil"},
	{"the last name for the first", approvalFile, "'{{first_name}}', p.first_name", "'{{first_name}}', p.last_name"},
	{"another version is approved", approvalFile, "case a.Version != c.Version:", "case false:"},
	{"an approval of another version gets the receipt", approvalFile, "case c.Receipt != nil && a.Version == c.Version:", "case c.Receipt != nil:"},
	{"approved while content runs", approvalFile, "case c.Content == ContentRunning:", "case false:"},
	{"approved without a text", approvalFile, "case c.Channels.SMS && c.Texts.SMS == \"\",\n\t\tc.Channels.Email && (c.Texts.Subject == \"\" || c.Texts.Body == \"\"):", "case false:"},
	{"a changed list is approved", approvalFile, "case list != a.List:", "case list == \"\":"},
	{"the list names no channel", approvalFile, "person_id::text || ' ' || channel, ','", "person_id::text, ','"},
	{"nobody is approved", approvalFile, "case receipt.SMS+receipt.Email == 0:", "case false:"},
	{"a text over a limit", approvalFile, "if len(tooLong) > 0 {", "if len(tooLong) > 3 {"},
	{"a repeat without confirmation", approvalFile, "if !slices.Contains(a.Repeats, r.ID) {", "if false && !slices.Contains(a.Repeats, r.ID) {"},
	{"any confirmation is enough", approvalFile, "if !slices.Contains(a.Repeats, r.ID) {", "if len(a.Repeats) == 0 && !slices.Contains(a.Repeats, r.ID) {"},
	{"the same brief is no repeat", approvalFile, "if r.SameBrief || r.SameRule {", "if r.SameRule {"},
	{"a rule in another order is another rule", approvalFile, "slices.Sort(parts)", ""},
	{"the same rule is no repeat", approvalFile, "if r.SameBrief || r.SameRule {", "if r.SameBrief {"},
	{"approvals do not wait for each other", approvalFile, "SELECT pg_advisory_xact_lock($1)", "SELECT $1::bigint"},
	{"the day of the clock, not of the approval", approvalFile, "b := sqlBuilder{today: calendar.Today(now)}", "b := sqlBuilder{today: calendar.Today(time.Now())}"},
	{"a message may repeat", approvalSQL, "CONSTRAINT messages_once UNIQUE (campaign_id, person_id, channel)", "CONSTRAINT messages_once UNIQUE (id, campaign_id)"},
	{"an SMS of 161 characters", approvalSQL, "char_length(body) <= 160", "char_length(body) <= 161"},
	{"an approved campaign can be changed", approvalSQL, "BEFORE UPDATE OR DELETE ON campaigns", "BEFORE DELETE ON campaigns"},
	{"an approved campaign can be deleted", approvalSQL, "BEFORE UPDATE OR DELETE ON campaigns", "BEFORE UPDATE ON campaigns"},
	{"a bare number may be a percentage", "internal/content/check.go", `b.kind != "percent" && b.kind != "lira"`, `b.kind != "lira"`},
	{"a bare number may be an amount", "internal/content/check.go", `b.kind != "percent" && b.kind != "lira"`, `b.kind != "percent"`},
	{"a gift allows no other word for it", warningsFile, "givenFree && isFree.MatchString(word)", "false && givenFree && isFree.MatchString(word)"},
	{"a gift allows every promise", warningsFile, "givenFree && isFree.MatchString(word)", "givenFree && (true || isFree.MatchString(word))"},
	{"a percentage does not allow a discount", warningsFile, `discount && word == "indirim"`, `false && discount && word == "indirim"`},
	{"a percentage allows every promise", warningsFile, `discount && word == "indirim"`, "discount"},
	{"a promise inside another word", warningsFile, "wordStart = `(?:^|[^\\p{L}])`", "wordStart = `(?:)`"},
	{"words of the brief are no numbers", checkFile, "numbers(rest, true)", "numbers(rest, false)"},
	{"a lone bir is a number", numbersFile, `n.kind == "" && !loneBir`, `n.kind == "" && (true || !loneBir)`},
}
