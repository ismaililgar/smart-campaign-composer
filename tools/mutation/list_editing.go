package main

const (
	partialFile = "internal/composer/partial.go"
	pacedFile   = "internal/mockllm/mock.go"
	streamFile  = "internal/httpapi/stream.go"
	typedFile   = "internal/httpapi/texts.go"
	viewFile    = "internal/httpapi/content.go"
	sampleFile  = "internal/httpapi/approval.go"
)

// listedEditing are the faults of the texts shown while they are written, of
// those typed by hand and of the preview for real recipients.
var listedEditing = []mutant{
	// The answer while it is written.
	{"half a character is shown", partialFile, "if !utf8.FullRune(s) {", "if false {"},
	{"half a pair of an emoji is shown", partialFile, "code >= 0xd800 && code < 0xdc00 &&", "false && code >= 0xd800 && code < 0xdc00 &&"},
	{"a repeated key changes what is shown", partialFile, "field != nil && !seen[key]", "field != nil"},
	{"the text of a channel that is off is shown", partialFile, "if on.Email {", "if true {"},
	{"a text that is too long is written on", partialFile, "case field != \"\":", "case false:"},
	{"an answer of any size is written on", partialFile, "case len(r.answer) > maxAnswer:", "case false:"},
	{"an answer that is too long is not stopped", partialFile, "\t\tr.stop()\n", ""},
	{"a text of 4,000 letters is stopped", checkFile, "RuneCountInString(f.text) > MaxTemplate {", "RuneCountInString(f.text) >= MaxTemplate {"},
	{"a stopped answer ends the production", writeFile, "messages = append(messages, again(problems))\n\t\t\tcontinue", "break"},
	{"the end of the caller counts as a long answer", writeFile, "r.problem != nil && ctx.Err() == nil", "err != nil"},
	{"the texts have no limit of tokens", writeFile, "MaxTokens: maxTokens, Piece", "Piece"},
	{"the segment has no limit of tokens", "internal/composer/loop.go", "MaxTokens: maxTokens,", ""},
	{"the first try stays on the screen", writeFile, "\t\t\tshow(content.Texts{})\n", ""},
	{"the mock gives no pieces", pacedFile, "if err == nil && r.Piece != nil {", "if false {"},
	{"the mock goes on after the end", pacedFile, "\t\t\t\treturn ctx.Err()\n", ""},

	// The stream.
	{"readers never hear of a change", streamFile, "\t\tclose(w.changed)\n", ""},
	{"an old production removes the entry of a new one", streamFile, "if l.writing[campaign] == w {", "if true {"},
	{"a finished production stays in memory", streamFile, "delete(l.writing, campaign)", "_ = campaign"},
	{"a stream does not say that it ended", streamFile, "\tsend(\"end\", struct{}{})\n", ""},
	{"every campaign shows the same texts", streamFile, "return l.writing[campaign]", "for _, w := range l.writing {\n\t\treturn w\n\t}\n\treturn nil"},
	{"readers hear of the end before the text is stored", viewFile, "\tdefer done()\n\ttexts, err := c.writeTexts(ctx, campaign, show)\n", "\ttexts, err := c.writeTexts(ctx, campaign, show)\n\tdone()\n"},

	// Texts typed by hand, in the database.
	{"a save does not look at the campaign", textsFile, "WHERE `+changeable+` RETURNING `+campaignColumns, id, version, t.SMS", "WHERE id = $1 AND $2::int > 0 RETURNING `+campaignColumns, id, version, t.SMS"},
	{"a save keeps the version", textsFile, "SET version = version + 1, texts_typed = true", "SET version = version, texts_typed = true"},
	{"a save is not marked as typed", textsFile, "texts_typed = true, content_problem", "texts_typed = false, content_problem"},
	{"a new production still counts as typed", textsFile, "THEN false ELSE texts_typed END", "THEN texts_typed ELSE texts_typed END"},
	{"a save leaves the old problem", textsFile, "texts_typed = true, content_problem = '',", "texts_typed = true,"},
	{"an SMS for a channel that is off is stored", textsFile, "WHEN sms_on AND $3::text", "WHEN $3::text"},
	{"an email for a channel that is off is stored", textsFile, "WHEN email_on AND $5::text", "WHEN $5::text"},
	{"any old save counts as a repeat", textsFile, "&& stands(t, c.Texts) {", "{"},
	{"a repeated save is refused", textsFile, "&& stands(t, c.Texts) {", "&& false {"},
	{"a repeat does not compare the body", textsFile, "same(sent.Subject, stored.Subject) &&\n\t\tsame(sent.Body, stored.Body)", "same(sent.Subject, stored.Subject)"},

	// Texts typed by hand, at the endpoint.
	{"a typed text is not checked", typedFile, "message := checkTyped(texts, campaign); message != \"\"", "message := checkTyped(texts, campaign); message == \"no\""},
	{"a typed secret is stored", typedFile, "if f.sent != nil && holdsSecret(*f.sent) {", "if f.sent != nil && holdsSecret(\"\") {"},
	{"an empty typed text counts as not sent", typedFile, "case !visible.Any(*f.sent):", "case false && !visible.Any(*f.sent):"},
	{"a zero byte reaches the database", typedFile, "case strings.ContainsRune(*f.sent, 0):", "case false:"},
	{"no text at all is a save", typedFile, "if *t == (content.Texts{}) {", "if false {"},
	{"a version to come is saved unchecked", typedFile, "if body.Version > campaign.Version {", "if false {"},
	{"a link typed by hand is refused", viewFile, `"link": true, "code"`, `"code"`},
	{"a number typed by hand is refused", viewFile, `"code": true, "number": true`, `"code": true`},
	{"a typed text with an unknown variable only warns", viewFile, `var onlyWarns = map[string]bool{`, `var onlyWarns = map[string]bool{"variable": true, `},
	{"nothing warns of a typed link", viewFile, "onlyWarns[p.Code] && !slices.Contains(v.Content.Warnings, s)", "false && !slices.Contains(v.Content.Warnings, s)"},
	{"the page does not learn that a text was typed", viewFile, "Typed: c.Typed,", ""},

	{"a card in the digits of another script is stored", maskFile, "case unicode.Is(unicode.Nd, r):", "case false:"},

	// The preview.
	{"the longest SMS is not in the preview", approvalFile, "ORDER BY char_length(sms) DESC NULLS LAST", "ORDER BY char_length(sms) ASC NULLS LAST"},
	{"the longest subject is not in the preview", approvalFile, "ORDER BY char_length(subject) DESC NULLS LAST", "ORDER BY char_length(subject) ASC NULLS LAST"},
	{"the longest body is not in the preview", approvalFile, "ORDER BY char_length(body) DESC NULLS LAST", "ORDER BY char_length(body) ASC NULLS LAST"},
	{"length is counted in bytes", approvalFile, "char_length(sms)", "octet_length(sms)"},
	{"four people in the preview", approvalFile, "LIMIT 3`, args...)", "LIMIT 4`, args...)"},
	{"the preview does not reach the page", sampleFile, "v.Samples[i] = sampleView(sample)", "_, _ = i, sample"},
}
