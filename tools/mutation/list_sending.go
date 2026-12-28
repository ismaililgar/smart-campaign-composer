package main

const (
	queueFile   = "internal/db/queue.go"
	slotFile    = "internal/db/slot.go"
	verdictFile = "internal/db/check.go"
	sendingSQL  = "internal/db/migrations/007_sending.sql"
	sendingFile = "internal/sending/sending.go"
	postFile    = "internal/sending/post.go"
)

// listedSending are the faults of the queue, the slots and the sender.
var listedSending = []mutant{
	// What was approved stays.
	{"one send key for all campaigns", sendingSQL, "send_key uuid NOT NULL UNIQUE DEFAULT gen_random_uuid()", "send_key uuid NOT NULL DEFAULT '00000000-0000-0000-0000-000000000001'"},
	{"the text of an approved message can change", sendingSQL, "NEW.subject, NEW.body, NEW.created_at)", "NEW.subject, OLD.body, NEW.created_at)"},
	{"the address of an approved message can change", sendingSQL, "NEW.channel, NEW.address,", "NEW.channel, OLD.address,"},
	{"a final state can be left", sendingSQL, "OR OLD.state = 'sending' AND NEW.state IN", "OR NEW.state IN"},
	{"approved messages can be deleted", sendingSQL, "CREATE TRIGGER messages_no_delete BEFORE DELETE ON messages\n    FOR EACH ROW EXECUTE", "CREATE TRIGGER messages_no_delete BEFORE DELETE ON messages\n    FOR EACH ROW WHEN (false) EXECUTE"},
	{"approved messages can be emptied", sendingSQL, "IF TG_OP = 'TRUNCATE' AND NOT EXISTS (SELECT FROM messages) THEN", "IF TG_OP = 'TRUNCATE' THEN"},
	{"a message can be added while the approval commits", sendingSQL, "WHERE id IN (SELECT campaign_id FROM added) FOR SHARE;", "WHERE id IN (SELECT campaign_id FROM added);"},
	{"the app says where a message stands", sendingSQL, "GRANT INSERT (campaign_id, person_id, channel, address, subject, body) ON messages", "GRANT INSERT ON messages"},
	{"the worker may change a text", sendingSQL, "GRANT UPDATE (state, attempt, next_at, reason) ON messages", "GRANT UPDATE ON messages"},
	{"a message added before the approval is approved", approvalFile, "case queuedBefore:", "case false && queuedBefore:"},

	// A message is held by one worker.
	{"two workers wait for one message", queueFile, "FOR UPDATE SKIP LOCKED", "FOR UPDATE"},
	{"two workers take one message", queueFile, "\t\t\tFOR UPDATE SKIP LOCKED\n", ""},
	{"a fresh lease looks too far ahead", queueFile, "OR next_at > clock_timestamp() + $4::interval", "OR next_at > now() + $3::interval"},
	{"a message of a campaign that is not approved", queueFile, "AND c.approved_at IS NOT NULL)", ")"},
	{"final messages are taken again", queueFile, "AND state IN ('queued', 'sending')\n", "AND state <> 'sent'\n"},
	{"the newest first", queueFile, "ORDER BY id LIMIT $2", "ORDER BY id DESC LIMIT $2"},
	{"the attempt keeps its number", queueFile, "attempt = attempt + 1", "attempt = greatest(attempt, 1)"},
	{"a result after the lease", queueFile, "AND m.state = 'sending' AND m.next_at > clock_timestamp()", "AND m.state = 'sending'"},
	{"a result of an attempt that was taken over", queueFile, "WHERE m.id = open.message_id AND m.attempt = open.number", "WHERE m.id = open.message_id"},
	{"a second result of an attempt", queueFile, "AND number = $2 AND ended_at IS NULL", "AND number = $2"},
	{"the key names no person", queueFile, "c.send_key || ':' || t.person_id || ':' || t.channel", "c.send_key || ':' || t.channel"},
	{"the key changes with the attempt", queueFile, "c.send_key || ':' || t.person_id || ':' || t.channel", "c.send_key || ':' || t.person_id || ':' || t.channel || t.attempt"},

	// Slots.
	{"slots of 9 ms", queueFile, "SlotInterval = 10500 * time.Microsecond", "SlotInterval = 9 * time.Millisecond"},
	{"slots far ahead", queueFile, "SlotAhead = 25 * time.Millisecond", "SlotAhead = 500 * time.Millisecond"},
	{"slots without a lock", slotFile, "WHERE channel = $1 FOR UPDATE\"", "WHERE channel = $1\""},
	{"slots of the past are handed out", slotFile, "THEN greatest(seen.next_at, seen.at) + $3::interval", "THEN seen.next_at + $3::interval"},
	{"a clock set back stops the channel", slotFile, "ELSE least(seen.next_at, seen.at + $4::interval)", "ELSE least(seen.next_at, seen.at + $4::interval * 5)"},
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
	// Not listed: no wait for a slot that was given. The next one is given at most
	// 25 ms ahead anyway, so a request leaves 25 ms early at worst and the limit holds.
	{"sent without a check when the database fails", sendingFile, "\t\tif err != nil {\n\t\t\tlog.Print(err)\n\t\t\ttime.Sleep(pause)\n\t\t\tcontinue\n\t\t}\n\t\tswitch verdict {", "\t\tif err != nil {\n\t\t\tverdict = db.MaySend\n\t\t}\n\t\tswitch verdict {"},
	{"uncertain is told as skipped", sendingFile, `State: "uncertain"`, `State: "skipped"`},
	{"a stop leaves the requests", sendingFile, "\tdefer requests.Wait()\n", ""},
	{"a result is written once at most", sendingFile, "\t\tif !time.Now().Before(until) {\n", "\t\tif true {\n"},
	{"100 requests at once", sendingFile, "atOnce  = 10 ", "atOnce  = 100 "},
	{"redirects are followed", postFile, "return http.ErrUseLastResponse }", "return nil }"},
	{"the proxy of the environment", postFile, "Proxy: nil,", "Proxy: http.ProxyFromEnvironment,"},
	{"every 200 is accepted", postFile, ` || answer.State != "accepted"`, ""},
	{"429 is final", postFile, `return db.Result{Outcome: "rate_limited", Reason: status}`, `return db.Result{State: "failed", Outcome: "rate_limited", Reason: status}`},
	{"an unknown result is final", postFile, `return db.Result{Outcome: "unknown", Reason: reason}`, `return db.Result{State: "failed", Outcome: "unknown", Reason: reason}`},
	{"the requests share one message", sendingFile, "\t\tfor _, m := range batch {\n", "\t\tfor range batch {\n\t\t\tm := batch[0]\n"},
}
