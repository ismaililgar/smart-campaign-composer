package main

const (
	providerFile = "internal/provider/provider.go"
	limitFile    = "internal/provider/record.go"
	outcomeFile  = "internal/provider/outcome.go"
	keysSQL      = "internal/provider/migrations/001_messages.sql"
)

// listedProvider are the faults of the mock provider.
var listedProvider = []mutant{
	// One message for one key.
	{"a key is not unique", keysSQL, "key     text        PRIMARY KEY,", "key     text        NOT NULL,"},
	{"the records are lost in a crash", keysSQL, "CREATE TABLE messages (", "CREATE UNLOGGED TABLE messages ("},
	{"a repeat replaces the content", providerFile, "DO UPDATE SET key = messages.key", "DO UPDATE SET body = EXCLUDED.body"},
	{"a repeat gets a new time", providerFile, "DO UPDATE SET key = messages.key", "DO UPDATE SET at = clock_timestamp()"},

	// The same key with another content.
	{"another address is the same message", providerFile, "(channel, address, subject, body) = ($2, $3, $4, $5) AS same", "(channel, subject, body) = ($2, $4, $5) AS same"},
	{"another subject is the same message", providerFile, "(channel, address, subject, body) = ($2, $3, $4, $5) AS same", "(channel, address, body) = ($2, $3, $5) AS same"},
	{"another body is the same message", providerFile, "(channel, address, subject, body) = ($2, $3, $4, $5) AS same", "(channel, address, subject) = ($2, $3, $4) AS same"},
	{"another content is accepted", providerFile, "case !same:", "case false && !same:"},

	{"unreadable keys become one key", providerFile, "len(key) <= maxKey && readAsSent(key) &&", "len(key) <= maxKey && utf8.ValidString(key) &&"},
	{"unreadable text is stored changed", providerFile, "case !readAsSent(m.Address + m.Subject + m.Body):", "case false && !readAsSent(m.Address+m.Subject+m.Body):"},

	// The limit.
	{"101 in a second", limitFile, "OFFSET 99 LIMIT 1", "OFFSET 100 LIMIT 1"},
	{"99 in a second", limitFile, "OFFSET 99 LIMIT 1", "OFFSET 98 LIMIT 1"},
	{"a window shorter than a second", limitFile, "t - interval '1 second'", "t - interval '900 milliseconds'"},
	{"no lock for a channel", limitFile, `WHERE name = $1 FOR UPDATE", m.Channel)`, `WHERE name = $1", m.Channel)`},
	{"one limit for both channels", limitFile, "WHERE channel = $1 AND passed ORDER BY", "WHERE $1::text IS NOT NULL AND passed ORDER BY"},
	{"refused requests count too", limitFile, "AND passed ORDER BY at DESC", "ORDER BY at DESC"},
	{"the time is read before the turn", limitFile, "SELECT clock_timestamp() AS t", "SELECT transaction_timestamp() AS t"},
	{"a refused request goes on", providerFile, "if !j.passed {", "if false && !j.passed {"},
	{"an unusable request is not recorded", providerFile, "if err := p.recordInvalid(ctx, m); err != nil {", "if err := error(nil); err != nil {"},
	{"Retry-After of no seconds", providerFile, `retry := "1"`, `retry := "0"`},
	{"Retry-After is a date cut short", providerFile, "at.Add(2*time.Second - time.Nanosecond)", "at.Add(time.Second)"},
	{"one alternation for both channels", providerFile, "p.refusals[channel].Add(1)", `p.refusals["sms"].Add(1)`},

	{"the work ends with the sender", providerFile, "context.WithoutCancel(r.Context())", "r.Context()"},

	// The errors.
	{"a temporary error stores the message", providerFile, "case Temporary:", `case "never":`},
	{"a random 429 stores the message", providerFile, "case RateLimited:", `case "never":`},
	{"a permanent refusal is an acceptance", providerFile, `state, reason = "refused", refusal`, `state, reason = "accepted", ""`},
	{"no delay", providerFile, "if outcome == Delayed {\n\t\tselect", "if outcome == \"never\" {\n\t\tselect"},
	{"stored after the delay", providerFile, "a, same, err := p.store(", "if outcome == Delayed {\n\t\ttime.Sleep(p.options.Delay)\n\t}\n\ta, same, err := p.store("},
	{"a dropped request is answered", providerFile, "case outcome == Dropped:", "case false:"},
	{"a dropped request stores nothing", providerFile, "switch outcome {\n\tcase Temporary:", "switch outcome {\n\tcase Dropped:\n\t\tpanic(http.ErrAbortHandler)\n\tcase Temporary:"},
	{"ready without the database", providerFile, "p.pool.Ping(ctx)", "ctx.Err()"},
	{"the draws of the rates overlap", outcomeFile, "draw -= part.rate", "draw -= 0"},
	{"another default rate", outcomeFile, "Temporary: 5,", "Temporary: 2,"},
	{"rates of more than 100 in all", outcomeFile, "if sum > 100+1e-9 {", "if sum > 200 {"},
	{"100 percent in all is too much", outcomeFile, "if sum > 100+1e-9 {", "if sum > 100 {"},
	{"a rate that is no number", outcomeFile, "!(rate >= 0 && rate <= 100)", "rate < 0 || rate > 100"},
}
