package main

const (
	queueFile   = "internal/db/queue.go"
	slotFile    = "internal/db/slot.go"
	verdictFile = "internal/db/check.go"
	sendingSQL  = "internal/db/migrations/007_sending.sql"
	sendingFile = "internal/sending/sending.go"
	placeFile   = "internal/db/place.go"
	placesSQL   = "internal/db/migrations/008_send_places.sql"
	postFile    = "internal/sending/post.go"
	askFile     = "internal/sending/ask.go"
	blockFile   = "internal/db/block.go"
	stopFile    = "internal/db/stop.go"
	retrySQL    = "internal/db/migrations/009_retry.sql"
	waitsSQL    = "internal/db/migrations/016_steady_waits.sql"
	countsSQL   = "internal/db/migrations/019_cancelled_requests.sql"
)

// listedSending are the faults of the queue, the slots and the sender.
var listedSending = []mutant{
	// What was approved stays.
	{"one send key for all campaigns", sendingSQL, "send_key uuid NOT NULL UNIQUE DEFAULT gen_random_uuid()", "send_key uuid NOT NULL DEFAULT '00000000-0000-0000-0000-000000000001'"},
	{"the text of an approved message can change", retrySQL, "NEW.subject, NEW.body, NEW.created_at)", "NEW.subject, OLD.body, NEW.created_at)"},
	{"the address of an approved message can change", retrySQL, "NEW.channel, NEW.address,", "NEW.channel, OLD.address,"},
	{"a final state can be left", retrySQL, "OR OLD.state = 'sending' AND NEW.state IN", "OR NEW.state IN"},
	{"approved messages can be deleted", sendingSQL, "CREATE TRIGGER messages_no_delete BEFORE DELETE ON messages\n    FOR EACH ROW EXECUTE", "CREATE TRIGGER messages_no_delete BEFORE DELETE ON messages\n    FOR EACH ROW WHEN (false) EXECUTE"},
	{"approved messages can be emptied", sendingSQL, "IF TG_OP = 'TRUNCATE' AND NOT EXISTS (SELECT FROM messages) THEN", "IF TG_OP = 'TRUNCATE' THEN"},
	{"a message can be added while the approval commits", sendingSQL, "WHERE id IN (SELECT campaign_id FROM added) FOR SHARE;", "WHERE id IN (SELECT campaign_id FROM added);"},
	{"the app says where a message stands", sendingSQL, "GRANT INSERT (campaign_id, person_id, channel, address, subject, body) ON messages", "GRANT INSERT ON messages"},
	{"the worker may change a text", sendingSQL, "GRANT UPDATE (state, attempt, next_at, reason) ON messages", "GRANT UPDATE ON messages"},
	{"a message added before the approval is approved", approvalFile, "case queuedBefore:", "case false && queuedBefore:"},

	// A message is held by one worker.
	{"two workers wait for one message", queueFile, "FOR UPDATE SKIP LOCKED", "FOR UPDATE"},
	{"two workers take one message", queueFile, "\t\t\tFOR UPDATE SKIP LOCKED\n", ""},
	{"a fresh lease looks too far ahead", queueFile, " AND NOT waiting\n\t\t\t\t\t\tAND next_at > steady_now() + $4::interval\n", " AND NOT waiting\n"},
	{"a fresh wait looks too far ahead", queueFile, " AND next_at > steady_now() + $5::interval\n", "\n"},
	{"a message of a campaign that is not approved", queueFile, "AND c.approved_at IS NOT NULL)", ")"},
	{"final messages are taken again", queueFile, "AND state IN ('queued', 'sending')\n", "AND state <> 'sent'\n"},
	{"the newest first", queueFile, "ORDER BY id LIMIT $2", "ORDER BY id DESC LIMIT $2"},
	{"the attempt keeps its number", queueFile, "attempt = attempt + 1", "attempt = greatest(attempt, 1)"},
	{"a result after the lease", queueFile, "AND m.state = 'sending' AND m.next_at > steady_now()", "AND m.state = 'sending'"},
	{"a result of an attempt that was taken over", queueFile, "WHERE m.id = open.message_id AND m.attempt = open.number", "WHERE m.id = open.message_id"},
	{"a second result of an attempt", queueFile, "AND number = $2 AND ended_at IS NULL", "AND number = $2"},
	{"the key names no person", queueFile, "c.send_key || ':' || t.person_id || ':' || t.channel", "c.send_key || ':' || t.channel"},
	{"the key changes with the attempt", queueFile, "c.send_key || ':' || t.person_id || ':' || t.channel", "c.send_key || ':' || t.person_id || ':' || t.channel || t.attempt"},

	// Slots.
	{"slots of 10.5 ms", queueFile, "slotShare  = 100 - places - 5", "slotShare  = 98"},
	{"the bound has no margin", queueFile, "slotShare  = 100 - places - 5", "slotShare  = 100 - places - 1"},
	{"slots far ahead", queueFile, "SlotAhead = 25 * time.Millisecond", "SlotAhead = 500 * time.Millisecond"},
	{"slots without a lock", slotFile, "WHERE channel = $1 FOR UPDATE\"", "WHERE channel = $1\""},
	{"slots of the past are handed out", slotFile, "THEN greatest(seen.next_at, seen.at) + $3::interval", "THEN seen.next_at + $3::interval"},
	{"a clock set back stops the channel", slotFile, "THEN least(seen.next_at, seen.at + $4::interval)", "THEN least(seen.next_at, seen.at + $4::interval * 5)"},
	{"one limit for both channels, of the slots", slotFile, `lock.Queue("SELECT FROM send_slots WHERE channel = $1 FOR UPDATE", channel)`, `lock.Queue("SELECT FROM send_slots WHERE $1 <> '' FOR UPDATE", channel)`},
	{"waiting for the lock counts as late", slotFile, "\ts := Slot{Read: time.Now()}\n", "\ts := Slot{Read: time.Now().Add(-time.Hour)}\n"},

	// The check.
	{"the permission of the other channel", verdictFile, "WHEN 'sms' THEN `+smsAllowed+` ELSE `+emailAllowed+` END", "WHEN 'email' THEN `+smsAllowed+` ELSE `+emailAllowed+` END"},
	{"only the last attempt may have arrived", verdictFile, "a.number < m.attempt", "a.number = m.attempt - 1"},
	{"an attempt without an outcome did not arrive", verdictFile, "(a.outcome IS NULL OR a.outcome NOT IN", "(a.outcome NOT IN"},
	{"the check ignores who holds the message", verdictFile, "WHERE m.id = $1 AND m.attempt = $2", "WHERE m.id = $1 AND $2 > 0"},
	{"a request longer than its lease", verdictFile, "leaseNeeded = RequestTime + time.Second", "leaseNeeded = time.Second"},

	// The sender.
	{"a late slot is used", sendingFile, "if time.Since(slot.Read) > slot.Wait+db.SlotLate || ends.begin.Err() != nil {", "if slot.Read.IsZero() || ends.begin.Err() != nil {"},
	{"a question leaves on a late slot", sendingFile, "if time.Since(slot.Read) > slot.Wait+db.SlotLate || ends.begin.Err() != nil {", "if verdict != db.Ask && time.Since(slot.Read) > slot.Wait+db.SlotLate || ends.begin.Err() != nil {"},
	// Not listed: no wait for a slot that was given. The next one is given at most
	// 25 ms ahead anyway, so a request leaves 25 ms early at worst and the limit holds.
	{"sent without a check when the database fails", sendingFile, "\t\tif err != nil {\n\t\t\tlog.Print(err)\n\t\t\ts.giveBack(ends.finish, m.Channel, slot)\n\t\t\ttime.Sleep(pause)\n\t\t\tcontinue\n\t\t}\n", "\t\tif err != nil {\n\t\t\tverdict = db.MaySend\n\t\t}\n"},
	{"a stop leaves the requests", sendingFile, "\tdefer requests.Wait()\n", ""},
	{"a result is written once at most", sendingFile, "\t\tif !time.Now().Before(until) {\n", "\t\tif true {\n"},
	{"100 requests at once", sendingFile, "atOnce  = 10 ", "atOnce  = 100 "},
	{"redirects are followed", postFile, "return http.ErrUseLastResponse }", "return nil }"},
	{"the proxy of the environment", postFile, "Proxy: nil, DialContext", "Proxy: http.ProxyFromEnvironment, DialContext"},
	{"every 200 is accepted", postFile, ` || answer.State != "accepted"`, ""},
	{"429 is final", postFile, `return db.Result{Outcome: "rate_limited", Reason: status, Wait`, `return db.Result{State: "failed", Outcome: "rate_limited", Reason: status, Wait`},
	{"an unknown result is final", postFile, `return db.Result{Outcome: "unknown", Reason: reason}`, `return db.Result{State: "failed", Outcome: "unknown", Reason: reason}`},
	{"the requests share one message", sendingFile, "\t\tfor _, m := range batch {\n", "\t\tfor range batch {\n\t\t\tm := batch[0]\n"},

	// The places of the requests that wait.
	{"a place is not held with the slot", slotFile, "SET held_until = seen.steady + $6::interval", "SET held_until = least('-infinity'::timestamptz, seen.steady + $6::interval)"},
	{"11 places", slotFile, "AND used.waiting < $5", "AND used.waiting <= $5"},
	{"30 rows of places", placesSQL, "generate_series(1, 60)", "generate_series(1, 30)"},
	{"a place is freed by time alone", slotFile, "count(*) FILTER (WHERE p.held_until > '-infinity') AS waiting,\n\t\t\t\tcount(*) FILTER (WHERE p.held_until = '-infinity' AND (p.late_until > seen.steady\n\t\t\t\t\tOR request_counts(p.message_id, seen.steady)))\n\t\t\t\t+ coalesce(sum((SELECT count(*) FROM unnest(p.forgotten) AS f (id)\n\t\t\t\t\tWHERE request_counts(f.id, seen.steady))) FILTER (WHERE p.forgotten <> '{}'), 0) AS late,\n\t\t\t\tcount(*) FILTER (WHERE p.late_until > seen.steady) AS fresh\n\t\t\tFROM send_places p, seen WHERE p.channel = $1\n\t\t), free AS (\n\t\t\tSELECT p.place FROM send_places p, seen, used\n\t\t\tWHERE p.channel = $1 AND p.held_until = '-infinity'", "count(*) FILTER (WHERE p.held_until > seen.steady) AS waiting,\n\t\t\t\tcount(*) FILTER (WHERE p.held_until = '-infinity' AND (p.late_until > seen.steady\n\t\t\t\t\tOR request_counts(p.message_id, seen.steady)))\n\t\t\t\t+ coalesce(sum((SELECT count(*) FROM unnest(p.forgotten) AS f (id)\n\t\t\t\t\tWHERE request_counts(f.id, seen.steady))) FILTER (WHERE p.forgotten <> '{}'), 0) AS late,\n\t\t\t\tcount(*) FILTER (WHERE p.late_until > seen.steady) AS fresh\n\t\t\tFROM send_places p, seen WHERE p.channel = $1\n\t\t), free AS (\n\t\t\tSELECT p.place FROM send_places p, seen, used\n\t\t\tWHERE p.channel = $1 AND p.held_until <= seen.steady"},
	{"a place is lost after a second", placeFile, "lostAfter = RequestTime + time.Second", "lostAfter = time.Second"},
	{"a clock set back keeps the places", placeFile, "held_until > steady_now() + $2::interval)", "held_until > steady_now() + $2::interval * 10000)"},
	{"freed without asking the provider", sendingFile, "if !s.providerAnswers(ctx, probe) {", "if probe == nil {"},
	{"freed though the provider does not answer", postFile, "\t\tlog.Print(err)\n\t\treturn false\n\t}\n\tresponse.Body.Close()", "\t\tlog.Print(err)\n\t\treturn true\n\t}\n\tresponse.Body.Close()"},
	{"freed though the provider is not ready", postFile, "return response.StatusCode == http.StatusOK", "return true"},
	{"freed without waiting 1.1 s", sendingFile, "!sleep(ctx, settle)", "!sleep(ctx, 0)"},
	{"late places are not counted", slotFile, "count(*) FILTER (WHERE p.held_until = '-infinity' AND (p.late_until", "count(*) FILTER (WHERE false AND p.held_until = '-infinity' AND (p.late_until"},
	{"a freed lost place is not late", placeFile, "late_until = steady_now() + $4::interval", "late_until = least('-infinity'::timestamptz, steady_now() + $4::interval)"},
	{"a place is freed after a timeout", sendingFile, "case timedOut: // held until it is lost", "case timedOut:\n\t\t\t\t\ts.giveBack(ends.finish, m.Channel, slot)"},
	{"a cut connection frees its place", sendingFile, "s.cut.add(m.Channel, slot)", "s.giveBack(ends.finish, m.Channel, slot)"},
	{"cut requests are never late", sendingFile, "lost[c.channel] = append(lost[c.channel], c.slot)", "s.giveBack(ctx, c.channel, c.slot)"},
	{"a late place counts for 60 s though its message is open", slotFile, "\n\t\t\t\t\tOR request_counts(p.message_id, seen.steady)))", "))"},
	{"a place of an open message is taken before others", slotFile, "ORDER BY still_out(p.message_id, seen.steady) IS TRUE,\n\t\t\t\tp.place", "ORDER BY p.place"},
	{"a place does not know its message", slotFile, "message_id = $8,\n", "message_id = nullif($8::bigint, $8),\n"},
	{"a decided message's request stops counting at once", countsSQL, "still_out(message, at)\n        OR EXISTS (SELECT FROM messages m WHERE m.id = message AND m.next_at > at)", "still_out(message, at)"},
	{"an open message's request stops counting with its lease", countsSQL, "SELECT still_out(message, at)\n", "SELECT still_out(message, at) AND EXISTS (SELECT FROM messages m WHERE m.id = message AND m.state <> 'sending')\n"},
	{"a request of a cancelled message stops counting with its lease", countsSQL, "still_out(message, at)\n        OR EXISTS (SELECT FROM messages m WHERE m.id = message AND m.next_at > at)", "EXISTS (SELECT FROM messages m WHERE m.id = message AND (m.state = 'sending' OR m.next_at > at))"},
	{"a request of a message uncertain for good stops counting with its lease", countsSQL, "m.state = 'uncertain'", "false"},
	{"the place of a cancelled message is given like any other", slotFile, "OR still_out(p.message_id, seen.steady) IS NOT TRUE)\n\t\t\tORDER BY still_out(p.message_id, seen.steady) IS TRUE,", "OR (SELECT m.state FROM messages m WHERE m.id = p.message_id) IS DISTINCT FROM 'sending')\n\t\t\tORDER BY (SELECT m.state FROM messages m WHERE m.id = p.message_id) IS NOT DISTINCT FROM 'sending',"},
	{"what a place kept is forgotten", slotFile, "forgotten = ARRAY(SELECT f.id FROM unnest(p.forgotten || p.message_id) AS f (id)\n\t\t\t\t\tWHERE request_counts(f.id, seen.steady))", "forgotten = '{}'"},
	{"a place forgets all but the last request", slotFile, "unnest(p.forgotten || p.message_id)", "unnest(ARRAY[p.message_id])"},
	{"forgotten requests are not counted", slotFile, "FILTER (WHERE p.forgotten <> '{}'), 0)", "FILTER (WHERE false), 0)"},
	{"places of open messages are taken beside held ones", slotFile, "(used.waiting = 0 AND used.fresh = 0", "(used.fresh = 0"},
	{"places of open messages are taken beside fresh ones", slotFile, "(used.waiting = 0 AND used.fresh = 0", "(used.waiting = 0"},
	{"a channel with too many late requests gets an error", slotFile, "greatest($7 - (SELECT late FROM used), 1)", "($7 - (SELECT late FROM used))"},
	{"a worker whose lease is over frees a place", placeFile, "AND attempt = $5 FOR SHARE", "AND $5 > 0 FOR SHARE"},
	{"a place that was given back knows its message", placeFile, "held_until = '-infinity', message_id = NULL\n\t\tWHERE", "held_until = '-infinity'\n\t\tWHERE"},
	{"a repeat frees no place", sendingFile, "if result.Arrived {", "if result.Arrived && !result.Arrived {"},
	{"a repeat is not seen", postFile, `arrived := response.Header.Get("Idempotent-Replayed") == "true"`, `arrived := response.Header.Get("Idempotent-Replayed") == "never"`},
	{"every answer is a repeat", postFile, `arrived := response.Header.Get("Idempotent-Replayed") == "true"`, `arrived := response.Header.Get("Idempotent-Replayed") != "never"`},
	{"a request found at the cancel stays late", askFile, `db.Result{State: "sent", Outcome: "found", Arrived: true}`, `db.Result{State: "sent", Outcome: "found"}`},
	{"a refused request found at the cancel stays late", askFile, `Reason: "refused by the provider", Arrived: true}`, `Reason: "refused by the provider"}`},
	{"a repeat frees a place though a request without one may be meant", placeFile, "(SELECT count(*) FROM earlier) >= (", "(SELECT count(*) FROM earlier) >= 0 * ("},
	{"a cancel without an answer needs no place", placeFile, "IN ('unknown', 'unavailable', 'no_answer')", "IN ('unknown', 'unavailable')"},
	{"a repeat frees every place of the message", placeFile, "LIMIT 1 FOR UPDATE", "FOR UPDATE"},
	{"a repeat frees the place that counts the longest", placeFile, "greatest(held_until, late_until)\n", "greatest(held_until, late_until) DESC\n"},
	{"a repeat frees a held place before a late one", placeFile, "ORDER BY held_until > '-infinity', greatest", "ORDER BY held_until = '-infinity', greatest"},
	{"a repeat frees its own place", placeFile, "SELECT place FROM send_places\n\t\t\tWHERE channel = $1 AND message_id = $2 AND (place, token) <> ($3, $4)", "SELECT place FROM send_places\n\t\t\tWHERE channel = $1 AND message_id = $2 AND $3::int > 0 AND $4::bigint > 0"},
	{"a place is kept after an answer", sendingFile, "\t\t\t\tcase over:\n\t\t\t\t\ts.giveBack(ends.finish, m.Channel, slot)\n", "\t\t\t\tcase over:\n"},
	{"a place is kept without permission", sendingFile, "if verdict != db.MaySend && verdict != db.Ask {", "if verdict == db.LeaseOver {"},
	{"a late slot keeps its place", sendingFile, "\t\t\t\ts.giveBack(ends.finish, m.Channel, slot)\n\t\t\t\tcontinue", "\t\t\t\tcontinue"},
	{"a failed check keeps its place", sendingFile, "\t\t\ts.giveBack(ends.finish, m.Channel, slot)\n\t\t\ttime.Sleep(pause)", "\t\t\ttime.Sleep(pause)"},
	{"an old holder frees a place", placeFile, "WHERE channel = $1 AND place = $2 AND token = $3`, channel", "WHERE channel = $1 AND place = $2 AND $3 >= 0`, channel"},
	{"an old holder makes a place late", placeFile, "AND token = $3 AND held_until > '-infinity'", "AND $3 >= 0 AND held_until > '-infinity'"},
	{"a place given back is made late", placeFile, "AND token = $3 AND held_until > '-infinity'", "AND token = $3"},
	{"a connection given up is closed, not reset", postFile, "tcp.SetLinger(0)", "tcp.SetLinger(-1)"},

	// The wait before the next try.
	{"the wait does not grow", postFile, "wait *= 2", "wait *= 1"},
	{"the wait is not random", postFile, "wait+rand.N(wait/2)", "wait+0*rand.N(wait/2)"},
	{"the wait passes the hour", postFile, "min(growingWait(d.Tries), d.SendLeft-since)", "growingWait(d.Tries)"},
	{"a waiting message looks like a lease of a clock set back", queueFile, "OR next_at > (SELECT at FROM seen) + $4::interval AND NOT waiting", "OR next_at > (SELECT at FROM seen) + $4::interval"},
	{"a waiting message of a clock set back is left", queueFile, "OR next_at > (SELECT at FROM seen) + $5::interval AND next_at > steady_now() + $5::interval\n", "\n"},
	{"the result does not say that it waits", queueFile, "waiting = $7::interval > '0'", "waiting = false AND $7::interval > '0'"},

	// A 429 makes its channel wait.
	{"a slot during the wait", slotFile, "AND (seen.blocked_until > seen.steady) IS NOT TRUE", "AND ($1 <> '')"},
	{"a waiting channel is taken from", queueFile, "AND s.blocked_until > t.at AND s.blocked_at <= t.at", "AND false"},
	{"a stop closes nothing while the channel waits", queueFile, "AND (NOT (SELECT blocked FROM seen) OR state = 'sending'\n", "AND (NOT (SELECT blocked FROM seen) OR false AND state = 'sending'\n"},
	{"what may have arrived is taken while the channel waits", queueFile, "\n\t\t\t\t\tAND NOT EXISTS (SELECT FROM attempts a WHERE a.message_id = m.id\n\t\t\t\t\t\tAND (a.outcome IS NULL OR a.outcome NOT IN `+neverArrived+`)))", ")"},
	{"a waiting channel is taken from without a stop", queueFile, "OR state = 'sending'\n\t\t\t\t\tAND EXISTS (SELECT FROM campaign_stops s WHERE s.campaign_id = m.campaign_id)", "OR state = 'sending'"},
	{"a channel waits for 3 hours at once", postFile, "\t\t\treturn db.LongestWait\n", "\t\t\treturn 3 * db.LongestWait\n"},
	{"a date makes a channel wait for a day", postFile, "min(at.Sub(from), db.LongestWait)", "min(at.Sub(from), 24*db.LongestWait)"},
	{"the shorter wait counts", blockFile, "blocked_until = greatest(seen.at + $2::interval, CASE", "blocked_until = coalesce(seen.at + $2::interval, CASE"},
	{"a clock set back prolongs the wait", blockFile, "WHEN s.blocked_at > seen.at THEN", "WHEN false THEN"},
	{"the wait is not started again", slotFile, "if err == nil && setBack {", "if err == nil && setBack && !setBack {"},
	{"a wait too large is short", postFile, "\t\t\treturn db.LongestWait\n", "\t\t\treturn defaultWait\n"},
	{"Retry-After 0 does not wait", postFile, "max(time.Duration(seconds)*time.Second, leastWait)", "time.Duration(seconds)*time.Second"},
	{"a date is measured by the clock of the worker", postFile, "\tif err != nil {\n\t\tfrom = time.Now()\n\t}", "\tif err != nil || !from.IsZero() {\n\t\tfrom = time.Now()\n\t}"},
	// Not listed: the result written after the wait could not be. That is only so
	// when the lease is over or the worker ends, and then the result is refused
	// by the same two bounds (tried for 70 s, also with a slow take: no difference).
	{"what is held stays held", sendingFile, "\t\tif slot.Blocked {", "\t\tif slot.Blocked && slot.Given {"},
	{"given back unsent may have arrived", verdictFile, "('rate_limited', 'no_permission', 'not_sent', 'found', 'no_record', 'no_answer')`", "('rate_limited', 'no_permission', 'found', 'no_record', 'no_answer')`"},

	// The end.
	{"no end after an hour", verdictFile, "hourToSend = time.Hour", "hourToSend = 100 * time.Hour"},
	{"the hour begins with a lease that sent nothing", verdictFile, "a.outcome IS NULL OR a.sent_at IS NOT NULL AND a.outcome NOT IN", "a.outcome IS NULL OR a.sent_at IS NULL OR a.outcome NOT IN"},
	{"a 4xx is tried again", postFile, "response.StatusCode >= 400 && response.StatusCode < 500", "response.StatusCode == 400"},
	{"a refusal after a lost answer is final", postFile, `case r.State == "failed" && d.MayHaveArrived:`, `case r.State == "failed" && d.MayHaveArrived && r.Arrived && !r.Arrived:`},
	{"a refused message is sent again", verdictFile, "case h.refused:", "case h.refused && sendLeft <= 0:"},

	// The cancel of what may have arrived.
	{"closed without a question", verdictFile, "case !d.MayHaveArrived:", "case !d.MayHaveArrived || d.MayHaveArrived:"},
	{"given up at once", verdictFile, "askFor = 70 * time.Minute", "askFor = time.Minute"},
	{"a limited question never ends", askFile, "if d.AskLeft-since <= 0 {", "if d.AskLeft-since <= -1000*time.Hour {"},
	{"a provider that does not know the cancel has cancelled", askFile, "\treturn noAnswer(m, status), over\n}", "\tif response.StatusCode == http.StatusNotFound {\n\t\treturn db.Result{Outcome: \"no_record\", Reason: status}, over\n\t}\n\treturn noAnswer(m, status), over\n}"},
	{"any 200 to a cancel has cancelled", askFile, "\t\tcase \"cancelled\":\n", "\t\tdefault:\n"},
	{"sent again after a cancel that may have left", verdictFile, "if !over && d.Questions > 0 {", "if !over && d.Questions > 1000 {"},
	{"any 410 is a cancelled key", postFile, `json.Unmarshal(read, &answer) == nil && answer.State == "cancelled"`, `(json.Unmarshal(read, &answer) == nil || answer.State == "")`},
	{"a cancelled key is a refusal", postFile, `json.Unmarshal(read, &answer) == nil && answer.State == "cancelled"`, `json.Unmarshal(read, &answer) == nil && answer.State == "none"`},
	{"no record is told as sent", askFile, "\t\tclosed := d.Final\n", "\t\tclosed := d.Final\n\t\tclosed.State = \"sent\"\n"},
	{"a refusal in the records is told as sent", askFile, "db.Result{State: \"failed\", Outcome: \"found\"", "db.Result{State: \"sent\", Outcome: \"found\""},
	{"questions keep their connection", askFile, ", DisableKeepAlives: true", ""},
	{"questions follow redirects", askFile, "\t\tCheckRedirect: noRedirect,\n", ""},
	{"the questions do not wait longer", askFile, "growingWait(d.Questions)", "growingWait(0*d.Questions)"},
	{"a cancel is sent as a message", sendingFile, "request, after = s.cancel, afterCancel", "request, after = s.post, afterCancel"},

	// Stopping.
	{"the check does not see the stop", verdictFile, "\tcase stopped:", "\tcase stopped && !permitted:"},
	{"no permission comes before the stop", verdictFile, "case !d.MayHaveArrived && !stopped && !permitted:", "case !d.MayHaveArrived && !permitted:"},
	{"the stop cancels what is being sent", waitsSQL, "CASE WHEN state = 'queued' THEN 'cancelled' ELSE state END", "CASE WHEN state IN ('queued', 'sending') THEN 'cancelled' ELSE state END"},
	{"the stop leaves what waits", waitsSQL, "next_at = CASE WHEN state = 'sending' THEN steady_now() ELSE next_at END", "next_at = next_at"},
	{"the stop takes the lease of a held message", waitsSQL, "(state = 'queued' OR state = 'sending' AND waiting)", "(state = 'queued' OR state = 'sending')"},
	{"the stop is of all campaigns", waitsSQL, "WHERE campaign_id = NEW.campaign_id AND (", "WHERE NEW.campaign_id > 0 AND ("},
	{"a campaign that is not approved is stopped", retrySQL, "IF NOT EXISTS (SELECT FROM campaigns WHERE id = NEW.campaign_id AND approved_at IS NOT NULL) THEN", "IF false THEN"},
	{"a stop can be removed", retrySQL, "CREATE TRIGGER campaign_stops_are_final BEFORE UPDATE OR DELETE", "CREATE TRIGGER campaign_stops_are_final BEFORE UPDATE"},
	{"the stops can be emptied", retrySQL, "IF TG_OP = 'TRUNCATE' AND NOT EXISTS (SELECT FROM campaign_stops) THEN", "IF TG_OP = 'TRUNCATE' THEN"},
	{"a completed campaign is stopped", stopFile, "SELECT $1 WHERE EXISTS (SELECT FROM messages WHERE campaign_id = $1 AND state IN ('queued', 'sending'))", "SELECT $1::bigint"},
	{"a second stop is an error", stopFile, "\n\t\tON CONFLICT (campaign_id) DO NOTHING", ""},
	{"a failed send of a stopped campaign waits on", queueFile, "AND a.outcome IN ('unknown', 'unavailable')", "AND a.outcome = 'none'"},
	{"a stopped campaign asks in a loop", queueFile, "AND a.outcome IN ('unknown', 'unavailable')", "AND a.outcome IS NOT NULL"},
}
