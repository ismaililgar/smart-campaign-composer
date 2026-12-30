package main

const (
	campaignSQL = "internal/db/campaigns.go"
	totalsFile  = "internal/db/totals.go"
	watchFile   = "internal/httpapi/watch.go"
	metricsFile = "internal/httpapi/metrics.go"
	summaryFile = "internal/httpapi/campaigns.go"
	readFile    = "internal/db/migrations/012_read_attempts.sql"
)

// listedWatching are the faults of the numbers of a campaign that is being sent,
// of the stream that shows them and of /metrics.
var listedWatching = []mutant{
	// The numbers of a channel and the state.
	{"what was sent long ago counts for the speed", campaignSQL, "AND a.ended_at > clock_timestamp() - $2::interval ", "AND $2::interval IS NOT NULL "},
	{"what lies ahead of the clock counts for the speed", campaignSQL, " AND a.ended_at <= clock_timestamp()", ""},
	{"earlier attempts count for the speed", campaignSQL, "a.message_id = m.id AND a.number = m.attempt\n", "a.message_id = m.id\n"},
	{"both channels have the numbers of one", campaignSQL, `numbersOf("email")`, `numbersOf("sms")`},
	{"a stopped campaign is still sending", campaignSQL, "case open && stopped:", "case false:"},
	{"a stopped campaign is completed", campaignSQL, "case cancelled:", "case false:"},
	{"the list calls a campaign with a message on its way completed", campaignSQL, "SELECT DISTINCT campaign_id FROM messages WHERE state IN ('queued', 'sending')", "SELECT DISTINCT campaign_id FROM messages WHERE state = 'queued'"},
	{"the list calls every stop a cancellation", campaignSQL, " AND s.cancelled)", ")"},
	{"a request that got a 503 cannot have arrived", campaignSQL, "(a.outcome IN ('unknown', 'unavailable') OR a.outcome IS NULL\n", "(a.outcome = 'unknown' OR a.outcome IS NULL\n"},
	{"what a dead worker sent is shown as sending", campaignSQL, " OR m.next_at <= (SELECT steady_now())", ""},
	{"what is on its way for the first time is uncertain", campaignSQL, "\n\t\tAND (a.number < m.attempt OR m.next_at <= (SELECT steady_now()))", ""},
	{"completed though uncertain ones are tried", campaignSQL, "p.Queued+p.Sending+p.UncertainOpen == 0", "p.Queued+p.Sending == 0"},
	{"those uncertain for good count as open", campaignSQL, "m.state = 'sending' AND m.shown = 'uncertain'", "m.shown = 'uncertain'"},
	{"an approved campaign is called ready", summaryFile, `if c.SendState != "" {`, "if false {"},
	{"the list calls no campaign being sent", summaryFile, "view(campaign), sending}", "view(campaign), sending && false}"},
	{"a campaign that is being stopped is not followed", summaryFile, " || campaign.SendState == db.SendStopping", ""},
	{"the app reads the reasons", readFile, "ended_at, outcome)", "ended_at, outcome, reason)"},

	// The stream.
	{"the last summary is not followed by the end", watchFile, "\t\t\tsend(\"end\", struct{}{})\n", ""},
	{"a stream goes on after the last message", watchFile, "if campaign.Progress.Completed {", "if false {"},
	{"the end of the process counts as that of the campaign", watchFile, "case <-c.live.ctx.Done():\n\t\t\treturn", "case <-c.live.ctx.Done():\n\t\t\tsend(\"end\", struct{}{})\n\t\t\treturn"},
	{"a stream does not see that the process stops", watchFile, "\t\tcase <-c.live.ctx.Done():\n\t\t\treturn\n", ""},
	{"a campaign without an approval is watched", watchFile, "err == nil && campaign.Progress == nil", "false"},
	{"a database that stands still is waited for", watchFile, "context.WithTimeout(ctx, summaryTimeout)", "context.WithCancel(ctx)"},
	{"a summary every 5 seconds", watchFile, "summaryEvery = time.Second", "summaryEvery = 5 * time.Second"},

	// The metrics.
	{"every attempt is a retry", totalsFile, "WHERE a.outcome IN ('accepted', 'refused', 'unknown', 'unavailable', 'rate_limited')\n\t\t\t\tOR a.outcome IS NULL AND a.number < m.attempt", ""},
	{"the request of a dead worker is forgotten", totalsFile, "OR a.outcome IS NULL AND a.number < m.attempt", ""},
	{"a request on its way counts already", totalsFile, " AND a.number < m.attempt", ""},
	{"the first request is a retry", totalsFile, "count(*) - 1 AS retries", "count(*) AS retries"},
	{"what is on its way is not in the queue", totalsFile, "WHERE state IN ('queued', 'sending')) AS open", "WHERE state = 'queued') AS open"},
	{"no database gives empty metrics", metricsFile, "http.StatusServiceUnavailable", "http.StatusOK"},
	{"a metric without its type", metricsFile, `# TYPE %s %s\n", name, help, name, kind)`, `# %s %s\n", name, help, name, kind)`},
}
