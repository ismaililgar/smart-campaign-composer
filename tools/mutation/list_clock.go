package main

const (
	steadyFile = "internal/db/steady.go"
	steadySQL  = "internal/db/migrations/015_steady_clock.sql"
)

// listedClock are the faults of the steady clock.
var listedClock = []mutant{
	{"steady_now is the clock of the database", steadySQL, "(SELECT at + greatest(least(clock_timestamp() - seen_at, '1 second'), '0') FROM steady_clock)", "NULL"},
	{"steady_now follows a jump forward", steadySQL, "least(clock_timestamp() - seen_at, '1 second')", "clock_timestamp() - seen_at"},
	{"steady_now follows a jump back", steadySQL, "greatest(least(clock_timestamp() - seen_at, '1 second'), '0')", "least(clock_timestamp() - seen_at, '1 second')"},
	{"steady_now stands between two beats", steadySQL, "at + greatest(least(clock_timestamp() - seen_at, '1 second'), '0')", "at"},
	{"a second row of the clock", steadySQL, "DEFAULT true CHECK (one)", "DEFAULT true"},
	{"a role may change more of the clock", steadySQL, "GRANT SELECT, UPDATE (at, seen_at) ON", "GRANT SELECT, UPDATE ON"},
	{"a beat adds a whole jump", steadyFile, "greatest(least(c.now - s.seen_at, '1 second'), '0'), c.now)", "greatest(c.now - s.seen_at, '0'), c.now)"},
	{"a beat takes the clock back", steadyFile, "greatest(least(c.now - s.seen_at, '1 second'), '0'), c.now)", "least(c.now - s.seen_at, '1 second'), c.now)"},
	{"a beat does not start the clock", steadyFile, "at = coalesce(s.at + greatest(least(c.now - s.seen_at, '1 second'), '0'), c.now)", "at = s.at + greatest(least(c.now - s.seen_at, '1 second'), '0')"},
	{"a beat reads the time before its turn", steadyFile, "SELECT FROM steady_clock FOR UPDATE", "SELECT FROM steady_clock"},
	{"beats are too far apart", steadyFile, "beatEvery = 300 * time.Millisecond", "beatEvery = 1500 * time.Millisecond"},
	{"the time away is not added", steadyFile, "if seen == nil { // never moved", "if true {"},
	{"beside a live keeper the gap is added", steadyFile, "WHERE s.seen_at = $1`", "WHERE $1::timestamptz IS NOT NULL`"},
	{"a swallowed jump comes back", steadyFile, "at = s.at + greatest(c.now - s.seen_at, '0'),", "at = c.now,"},
	{"nobody watches before the gap is added", steadyFile, "if !pauseFor(ctx, beatWatch) {", "if !pauseFor(ctx, 0) {"},
	{"a start that failed is not tried again", steadyFile, "if started = err == nil; !started", "if started = true; !started"},
	{"a keeper stops at an error", steadyFile, "for ctx.Err() == nil {\n\t\t// At most", "for ctx.Err() == nil && logged.IsZero() {\n\t\t// At most"},
	{"a beat does not end with its context", steadyFile, "call, cancel := context.WithTimeout(ctx, beatLimit)\n\tdefer cancel()\n\tbatch", "call, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*beatLimit)\n\tdefer cancel()\n\tbatch"},
}
