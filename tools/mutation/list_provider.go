package main

const (
	providerFile = "internal/provider/provider.go"
	limitFile    = "internal/provider/record.go"
	outcomeFile  = "internal/provider/outcome.go"
	keysSQL      = "internal/provider/migrations/001_messages.sql"
	windowFile   = "internal/provider/window.go"
	startFile    = "cmd/mock-provider/main.go"
	usableFile   = "internal/provider/usable.go"
)

// listedProvider are the faults of the mock provider.
var listedProvider = []mutant{
	// One message for one key.
	{"a key is not unique", keysSQL, "key     text        PRIMARY KEY,", "key     text        NOT NULL,"},
	{"the records are lost in a crash", keysSQL, "CREATE TABLE messages (", "CREATE UNLOGGED TABLE messages ("},
	{"a repeat replaces the content", limitFile, "DO UPDATE SET key = messages.key", "DO UPDATE SET body = EXCLUDED.body"},
	{"a repeat gets a new time", limitFile, "DO UPDATE SET key = messages.key", "DO UPDATE SET at = clock_timestamp()"},

	// The same key with another content.
	{"another address is the same message", limitFile, "(channel, address, subject, body) = ($1, $3, $4, $5) AS same", "(channel, subject, body) = ($1, $4, $5) AS same"},
	{"another subject is the same message", limitFile, "(channel, address, subject, body) = ($1, $3, $4, $5) AS same", "(channel, address, body) = ($1, $3, $5) AS same"},
	{"another body is the same message", limitFile, "(channel, address, subject, body) = ($1, $3, $4, $5) AS same", "(channel, address, subject) = ($1, $3, $4) AS same"},
	{"another content is accepted", providerFile, "case !j.same:", "case false && !j.same:"},

	{"unreadable keys become one key", providerFile, "len(key) <= maxKey && readAsSent(key) &&", "len(key) <= maxKey && utf8.ValidString(key) &&"},
	{"unreadable text is stored changed", providerFile, "case !readAsSent(m.Address + m.Subject + m.Body):", "case false && !readAsSent(m.Address+m.Subject+m.Body):"},

	// The limit.
	{"101 in a second", limitFile, "LIMIT 1 OFFSET 99", "LIMIT 1 OFFSET 100"},
	{"99 in a second", limitFile, "LIMIT 1 OFFSET 99", "LIMIT 1 OFFSET 98"},
	{"a window shorter than a second", limitFile, "t - interval '1 second'", "t - interval '900 milliseconds'"},
	{"no lock for a channel", limitFile, `WHERE name = $1 FOR UPDATE", m.Channel)`, `WHERE name = $1", m.Channel)`},
	{"one limit for both channels", limitFile, "WHERE channel = $1 AND passed\n\t\t\t\tORDER BY id", "WHERE $1::text IS NOT NULL AND passed\n\t\t\t\tORDER BY id"},
	{"refused requests count too", limitFile, "WHERE channel = $1 AND passed\n\t\t\t\tORDER BY id", "WHERE channel = $1\n\t\t\t\tORDER BY id"},
	{"the time is read before the turn", limitFile, "SELECT clock_timestamp() AS t", "SELECT transaction_timestamp() AS t"},
	{"a refused request goes on", providerFile, "case !j.passed || outcome == RateLimited:", "case outcome == RateLimited:"},
	{"a message over the limit is stored", limitFile, "FROM judged WHERE passed AND $8", "FROM judged WHERE $8"},
	{"a message carries another time than it was judged by", limitFile, "$6, $7, t FROM judged", "$6, $7, clock_timestamp() FROM judged"},
	{"an unusable request is not recorded", providerFile, "if err := p.recordInvalid(ctx, m); err != nil {", "if err := error(nil); err != nil {"},
	{"Retry-After of no seconds", providerFile, `retry := "1"`, `retry := "0"`},
	{"Retry-After is a date cut short", providerFile, "at.Add(2*time.Second - time.Nanosecond)", "at.Add(time.Second)"},
	{"one alternation for both channels", providerFile, "p.refusals[channel].Add(1)", `p.refusals["sms"].Add(1)`},
	{"the machine's second is shorter", limitFile, "settled < $12::bigint - 1000000000", "settled < $12::bigint - 850000000"},
	{"the machine's second is longer", limitFile, "settled < $12::bigint - 1000000000", "settled < $12::bigint - 1200000000"},
	{"records of another boot that lie ahead shut the channel", limitFile, " OR at > t END", " END"},
	{"the limit is open again exactly a second after another boot", limitFile, "at < t - interval '1 second'", "at <= t - interval '1 second'"},
	{"records of another boot do not count", limitFile, "ELSE at < t - interval '1 second' OR at > t END", "ELSE true END"},
	{"the clock of the database judges this boot too", limitFile, "coalesce(settled < $12::bigint - 1000000000, false)", "coalesce(settled < $12::bigint - 1000000000, false) AND at < t - interval '1 second'"},

	// A cancelled key.
	{"a cancel is answered but not stored", providerFile, "err = p.pool.SendBatch(ctx, batch).Close()\n\treturn a, err\n}\n\n// look", "p.pool.SendBatch(ctx, batch).Close()\n\treturn answer{State: cancelled}, nil\n}\n\n// look"},
	{"a cancel changes an accepted message", providerFile, "ON CONFLICT (key) DO UPDATE SET key = messages.key", "ON CONFLICT (key) DO UPDATE SET state = 'cancelled'"},
	{"a cancel is recorded as passed", providerFile, "nullif(channel, ''), $1, false,\n\t\t\t\tCASE state", "nullif(channel, ''), $1, true,\n\t\t\t\tCASE state"},
	{"a cancelled key is another content", providerFile, "case a.State == cancelled: // whatever", "case j.same && a.State == cancelled: // whatever"},
	{"a message with a cancelled key is accepted", providerFile, "writeJSON(w, http.StatusGone, answer{State: a.State})", "writeJSON(w, http.StatusOK, answer{State: \"accepted\"})"},
	{"a gone message is recorded as another content", limitFile, "WHEN state = 'cancelled' THEN 'gone'\n", "\n"},

	// A repeat says so.
	{"the first acceptance is marked as a repeat", providerFile, "if j.known {", "if true {"},
	{"a repeat is not marked", providerFile, "if j.known {", "if false {"},
	{"every message looks like a repeat to the database", limitFile, "EXISTS (SELECT FROM messages WHERE key = $2)", "EXISTS (SELECT FROM messages)"},

	// The limit by the clock of the process.
	{"the window is ignored", limitFile, "w.free(), boot, since).", "w.free() || true, boot, since)."},
	{"a window of less than a second", windowFile, "> time.Second", "> 900*time.Millisecond"},
	{"the window counts from the judging, not the commit", limitFile,
		"err = conn.SendBatch(ctx, batch).Close()\n\tw.done(j.passed, err)",
		"judged := time.Now()\n\terr = conn.SendBatch(ctx, batch).Close()\n\tw.done(j.passed, err)\n\tif err == nil && j.passed {\n\t\tw.committed[(w.next+limit-1)%limit] = judged\n\t}"},
	{"an unknown result is not counted", windowFile, "min(w.unknown+1, limit)", "min(w.unknown, limit)"},
	{"only 99 unknown results are counted", windowFile, "min(w.unknown+1, limit)", "min(w.unknown+1, limit-1)"},
	{"a provider listens at once", startFile, "case <-time.After(quiet):", "case <-time.After(0):"},
	{"a start does not wait for the commits left at work", startFile, "err := provider.Settle(ctx, pool); err != nil", "err := error(nil); err != nil"},

	// A request answered 503 stores nothing afterwards.
	{"a transaction has no end of its own", limitFile, "set_config('transaction_timeout', $1, true)", "set_config('application_name', $1, true)"},
	{"a request does not hold its key", limitFile, "holdKey(ctx, first, m.Key)", `holdKey(ctx, first, m.Key+" ")`},
	{"the state is told while the request is undecided", providerFile, "batch := &pgx.Batch{}\n\tholdKey(ctx, batch, key)", "batch := &pgx.Batch{}\n\tholdKey(ctx, batch, key+\" \")"},
	{"a request that is read is not known to be undecided", providerFile, "p.pending.add(m.Key)", `p.pending.add(m.Key+" ")`},
	{"a request is undecided until its delay is over", providerFile, "decided() // before the delay", "// decided() // before the delay"},
	{"the channel is locked before the judging is sent", limitFile, "holdKey(ctx, first, m.Key)\n",
		"holdKey(ctx, first, m.Key)\n\tfirst.Queue(\"SELECT FROM channels WHERE name = $1 FOR UPDATE\", m.Channel)\n"},

	// The limit by the clock of the machine, which providers on it share.
	{"the time a message was settled is ignored", limitFile, "coalesce(settled < $12::bigint - 1000000000, false)", "true"},
	{"a message not settled counts as settled long ago", limitFile, "coalesce(settled < $12::bigint - 1000000000, false)", "coalesce(settled < $12::bigint - 1000000000, true)"},
	{"another boot is judged by the clock since this one", limitFile, "CASE WHEN boot = $11 THEN", "CASE WHEN $11::text IS NOT NULL THEN"},
	{"a message is settled by a time before its commit", limitFile, "w.lastID, w.lastSince = id, after", "w.lastID, w.lastSince = id, after-(after-since)"},
	{"nothing is settled", limitFile, "AND id <= $2`", "AND id < 0 AND id <= $2`"},
	{"what another provider passed since is settled too", limitFile, "AND id <= $2`", "AND (id <= $2 OR true)`"},

	// What no service would take.
	{"any address and text is taken", providerFile, `return m, refused(m)`, `return m, nil`},
	{"a phone number of 7 digits", usableFile, `[0-9]{7,14}$`, `[0-9]{6,14}$`},
	{"a phone number of 9 digits at least", usableFile, `[0-9]{7,14}$`, `[0-9]{8,14}$`},
	{"a phone number of 16 digits", usableFile, `[0-9]{7,14}$`, `[0-9]{7,15}$`},
	{"a phone number of 14 digits at most", usableFile, `[0-9]{7,14}$`, `[0-9]{7,13}$`},
	{"a phone number that starts with 0", usableFile, `[1-9][0-9]`, `[0-9][0-9]`},
	{"a phone number without a plus", usableFile, `^\+[1-9]`, `^\+?[1-9]`},
	{"a phone number with more after it", usableFile, "{7,14}$`", "{7,14}`"},
	{"an email address of 255 bytes", usableFile, `maxEmailAddress = 254`, `maxEmailAddress = 255`},
	{"an email address of 253 bytes at most", usableFile, `maxEmailAddress = 254`, `maxEmailAddress = 253`},
	{"an email address without a local part", usableFile, `local != "" &&`, `local != "-" &&`},
	{"an email address with two @", usableFile, `!strings.Contains(domain, "@") &&`, ``},
	{"an email address without a dot in the domain", usableFile, `strings.Contains(strings.Trim(domain, "."), ".")`, `domain != ""`},
	{"a domain with a dot at its end only", usableFile, `strings.Trim(domain, ".")`, `domain`},
	{"an email address with a space", usableFile, `unicode.IsSpace(r) || unicode.IsControl(r)`, `unicode.IsControl(r)`},
	{"an email address with a control character", usableFile, `unicode.IsSpace(r) || unicode.IsControl(r)`, `unicode.IsSpace(r)`},
	{"a subject that shows nothing", usableFile, `!visible.Any(m.Subject)`, `m.Subject == ""`},
	{"a body that shows nothing", usableFile, `!visible.Any(m.Body)`, `m.Body == ""`},
	{"the provider takes an SMS of 161 characters", usableFile, `maxSMSText     = 160`, `maxSMSText     = 161`},
	{"an SMS of 159 characters at most", usableFile, `maxSMSText     = 160`, `maxSMSText     = 159`},
	{"a subject of 81 characters", usableFile, `maxSubjectText = 80`, `maxSubjectText = 81`},
	{"a subject of 79 characters at most", usableFile, `maxSubjectText = 80`, `maxSubjectText = 79`},
	{"an email of 2001 characters", usableFile, `maxEmailText   = 2000`, `maxEmailText   = 2001`},
	{"an email of 1999 characters at most", usableFile, `maxEmailText   = 2000`, `maxEmailText   = 1999`},
	{"a subject counted in bytes", usableFile, `utf8.RuneCountInString(m.Subject)`, `len(m.Subject)`},
	{"a body counted in bytes", usableFile, `utf8.RuneCountInString(m.Body)`, `len(m.Body)`},

	{"the work ends with the sender", providerFile, "context.WithoutCancel(r.Context())", "r.Context()"},

	// The errors.
	{"a temporary error stores the message", limitFile, "stores := outcome != Temporary && outcome != RateLimited", "stores := outcome != RateLimited"},
	{"a random 429 stores the message", limitFile, "stores := outcome != Temporary && outcome != RateLimited", "stores := outcome != Temporary"},
	{"a permanent refusal is an acceptance", limitFile, `state, reason = "refused", refusal`, `state, reason = "accepted", ""`},
	{"no delay", providerFile, "if outcome == Delayed && j.record.State != cancelled {", "if false {"},
	{"stored after the delay", providerFile, "j, err := p.judge(ctx, m, outcome)", "if outcome == Delayed {\n\t\ttime.Sleep(p.options.Delay)\n\t}\n\tj, err := p.judge(ctx, m, outcome)"},
	{"a dropped request is answered", providerFile, "case outcome == Dropped:", "case false:"},
	{"a dropped request stores nothing", providerFile, "j, err := p.judge(ctx, m, outcome)", "if outcome == Dropped {\n\t\tpanic(http.ErrAbortHandler)\n\t}\n\tj, err := p.judge(ctx, m, outcome)"},
	{"ready without the database", providerFile, "p.pool.Ping(ctx)", "ctx.Err()"},
	{"the draws of the rates overlap", outcomeFile, "draw -= part.rate", "draw -= 0"},
	{"another default rate", outcomeFile, "Temporary: 5,", "Temporary: 2,"},
	{"rates of more than 100 in all", outcomeFile, "if sum > 100+1e-9 {", "if sum > 200 {"},
	{"100 percent in all is too much", outcomeFile, "if sum > 100+1e-9 {", "if sum > 100 {"},
	{"a rate that is no number", outcomeFile, "!(rate >= 0 && rate <= 100)", "rate < 0 || rate > 100"},
}
