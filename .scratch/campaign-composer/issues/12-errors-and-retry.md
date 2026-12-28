# 12: Errors, retry and stopping

**What to build:** When the provider gives an error, each message is retried in the way that suits the error or closed with its reason; no message is left hanging. The marketer can stop a running send for good.

**Blocked by:** 10 (Sending within the rate limit)

**Status:** ready-for-agent

**Estimate:** 4 h, 80 min of them the user (2.5 h and the 1.5 h of 16). **Actual:** -

**Way of working (user, 2026-12-28): critical, not to be forgotten or cut.** Tests by one subagent and code by another, planted faults and the blind check stay, whatever is made leaner elsewhere.

- [ ] On 429, `Retry-After` is applied in both formats and all workers of that channel wait; the other channel is not affected
- [ ] The wait of a `Retry-After` date is the date minus the `Date` header of the same answer, never less than 1 s, so that a clock of the worker that differs from the one of the provider does not matter. Tested with a worker clock an hour ahead and an hour behind. Without a usable `Date` header the clock of the worker is used, with the same 1 s at least
- [ ] A missing or malformed `Retry-After` falls back to a safe default wait
- [ ] 5xx, timeouts and dropped connections are retried with a growing wait and random jitter: from 2 seconds to at most 5 minutes
- [ ] The time of the next attempt is in the database; the worker sends other messages meanwhile, and a restart does not lose it
- [ ] Other 4xx are not retried; the message becomes "failed" with its reason
- [ ] Attempts end 1 hour after the first one; nothing exceeds this, 429 included
- [ ] A message that was accepted but whose connection dropped is retried, and the provider records a single delivery
- [ ] If permission is withdrawn for a message with an unknown result, it is not sent again; its state is queried. If accepted it becomes "sent", without a record "skipped", without an answer "uncertain"
- [ ] A message with an unknown result whose retry time has run out is also queried before it is closed
- [ ] The state of a message is queried only when no request for it can still be on its way (path 4 of 09): no earlier than 10 s after the attempt was sent, also when the connection dropped at once or another worker took the message over. Tried in 09: asked after 1 s the provider says "no record" and delivers later
- [ ] A message that 10 would close as "uncertain" is first asked for at the provider, and one that is tried without end in 10 ends after the hour (paths 9 and 10 of 10)
- [ ] After the provider stood still for a second, what it refused with a 429 is sent within seconds, not at the end of the lease (path 13 of 10: 60 of 1,060)
- [ ] Compose runs the provider with the default error rates of `DECISIONS.md` again
- [ ] The README names the limitation of S2: a request that arrives more than 60 s after it was sent

Stopping (from 14):

- [ ] Before stopping, the screen says clearly that sent messages cannot be recalled and asks for confirmation
- [ ] Waiting messages become "cancelled"; no check made after the stop is recorded results in a send
- [ ] Messages on their way to the provider are closed with their real result
- [ ] Messages with an unknown result are not sent again; their state is queried
- [ ] A repeated stop has no effect; a stopped campaign cannot be resumed
- [ ] The mutation list is extended with the rules of this ticket and `make test-mutation` passes

From 16, the chaos test (merged on 2026-12-28). It is never cut:

- [ ] The six rules in `DECISIONS.md` are checked without tolerance
- [ ] The outcomes are read in their widest wording: messages delivered in a second are counted, not only requests let through (117 against 100 in the review of 09)
- [ ] The check rests on comparing the provider's records with the database, not on worker counters
- [ ] Every type of error, a worker crash, a withdrawn permission and a stop are counted as having really happened; the test fails if one is missing
- [ ] The test is shown to fail when the provider's deduplication, the permission check and the rate limit are each turned off
- [ ] `make test` runs it with a fixed seed, `make test-chaos` runs many rounds with different seeds; a seed that finds an error is printed
- [ ] A failed test is not retried automatically
- [ ] The test starts at the brief: the same brief request and the same approval are repeated, also at the same time, and each person still gets one message per channel

## After Wednesday

Edge cases of critical topics that may wait until the limit of the plan starts again (user, 2026-12-29).

- [ ] From 10: something on the way cuts connections one by one, keeps the requests and passes them on together: a hole. Three cut every 2 s for 14 s, 21 kept: 109 arrived in a second. Up to 4 for every look of about 1.6 s are not counted
- [ ] From 10: the clock of the database jumps forward by more than 60 s while given-up requests are counted: the count ends at once (tested), and what arrives then is not counted. Whether more than 100 messages, not only requests, can arrive is `UNTRIED: possible hole`
- [ ] A request given up stays in the network for more than 60 s after it was sent and then arrives, while its message was closed as "skipped", "cancelled" or "failed" because the provider had no record: a hole (rule 6). Tried with a closing after 10 s: 20 of 20 such messages were closed wrongly; with 60 s 0 of 20. Longer than 60 s itself is `UNTRIED: possible hole`. The user lets it wait (2026-12-29); it is a limitation in `DECISIONS.md`, and the 60 s change if the trials after Wednesday say so
- [ ] A `Retry-After` of hours, or a wrong one far in the future, stops its channel for as long as it says: `UNTRIED: possible hole`. The AI proposed at most 1 h without having tried it; the user put it after Wednesday
- [ ] If time is left: the clock of the database jumps forward by an hour and messages with one failed try end as "failed" (about 30 of 1,200)

## Prototypes

One round, 2026-12-29, outside the repository: the real provider code, PostgreSQL 17.12, senders as in the tests of 10, a worker process killed with SIGKILL. "Most" is the most requests of a channel, questions included, that arrived in any second. The provider never refused one for the limit.

| Tried | Came out |
|---|---|
| Default error rates, 2 and 4 senders, 1,000 messages per channel | Most 88 and 89; all final after 22 and 31 s; 73 to 75 a second in the middle (87 without errors) |
| Stop in a campaign of 10,000 messages, 4 senders, 15% 503 and 5% dropped | 79 ms for the stop; all final 10 s later; nothing left more than 200 ms after it; a second stop changes nothing |
| 429 with `Retry-After` 3 s, as a date of a provider 1 h ahead and 1 h behind, malformed | The channel waits 3.0, 4.0, 4.0 and 5.0 s (4 s was what the date said); 1 or 2 requests already on their way arrive; the other channel is not touched |
| Questions through the slots, 600 beside 600 messages, the network still for 1 s | Most 96 |
| Questions beside the slots, 10 at once (control) | **Most 387 in a second** |
| Requests given up arrive 14 s after a stop; "no record" counts after 10 s | **20 of 20 say "cancelled" and arrived** |
| The same, "no record" counts after 60 s | 0 of 20; closed after 57 s |
| The stop cancels waiting messages by looking at their attempts, 2% of the changes take 1.5 s | **3 of 4 runs: a message "cancelled" that the provider accepted.** The statement sees the row as it is now, but the attempts as they were when it began |
| The stop cancels only `queued`, the workers close the rest | 0 of 3 runs |
| Clock of the database 1 h forward, 40 s back | Most 88; 17 and 49 s. Forward: about 30 of 1,200 "failed", their hour was over |
| Clock 1 h back | **One message hung for more than 90 s**: it was to be asked for an hour later. A time in the future now counts from the next attempt: all final after 23 s |
| The hour is over, provider there; away | 0 more messages sent; 27 accepted ones become "sent", 53 "failed"; away for 71 min: "uncertain" |
| A worker killed, 700 people, permissions withdrawn, then a stop | True in every row; the 23 attempts of the dead worker are closed 105 s after the stop |
| Go's HTTP client, a GET on a connection it kept | 2 questions, **3 requests**; with a connection for each: 2 |
| Requests given up or cut arrive late, with the new retries (tests of 10) | Most 97 |

## Design

**Migration 009.** `messages.waiting` (between two attempts), state `cancelled`; `send_slots.blocked_at`, `blocked_until`; outcomes `unavailable` (5xx), `not_sent`, `found`, `no_record`, `no_answer`; table `campaign_stops` (campaign, time): the app may only add, nobody changes or removes a row, so a stop cannot be undone and the trigger of the approved campaign stays as it is.

**Wait.** `min(2 s * 2^n, 200 s)` and up to half of it more at random, n = earlier attempts without a result: 2 s to 5 min. In `next_at`, never after the end of the hour. While `waiting`, a `next_at` more than 300.5 s ahead comes from a clock set back; for a lease it stays 60.5 s.

**429.** The channel waits (`blocked_until`), the message is due at once. A slot is not given before. The longer of two waits counts. A clock set back starts the wait again (`blocked_at`). Seconds, or the date minus the `Date` of the same answer; at least 1 s, 5 s without a usable value. No upper bound until after Wednesday (S4).

**What the check decides**, in one snapshot, first match: stopped → `cancelled`; no permission → `skipped`; refused with a 4xx → `failed`; 1 h since the first request left → `failed`; else send. If an earlier attempt may have arrived (any outcome but a 429, `no_permission`, `not_sent` and those of a question), the provider is asked before any of these. A 4xx after such an attempt is not final either.

**Asking**, `GET /messages/{key}`: takes a slot and a place like a message, a connection of its own (Go repeats nothing). Not before 10 s after the last request left. `accepted` → `sent`, `refused` → `failed`. "No record", only with the provider's own body, closes the message once 10 s have passed after a 5xx, or 60 s after a request without any answer; before that it is asked again. No answer: asked again with the growing wait, `uncertain` after 70 min.

**Stop.** `POST /api/campaigns/{id}/stop` adds the row if a message is not final; the same transaction cancels what is `queued` and makes the waiting ones due. Twice, or on a completed one: 200 with the present state. Not approved: 409. The page asks first, then says "Gönderim durduruluyor", then "Gönderim durduruldu", with "iptal edildi" among the numbers.

**Interface**, for the two subagents:

```go
// internal/db
type Decision struct {
	Verdict                             // MaySend, Close, Ask, AskLater, LeaseOver
	Final          Result               // Close, and Ask when "no record" is certain
	Wait           time.Duration        // AskLater
	CertainIn      time.Duration        // until "no record" counts
	SendLeft, AskLeft time.Duration     // of the 60 and the 70 minutes
	MayHaveArrived bool
	Tries, Questions int                // so far without a result
}
func (q *Queue) Check(ctx context.Context, m Leased) (Decision, error)
type Result struct { /* as before, and */ Wait time.Duration }  // not final: until the next try
func (q *Queue) Block(ctx context.Context, channel string, wait time.Duration) error
func (s *Store) Stop(ctx context.Context, campaign int64) (Progress, error)   // ErrNotApproved
// Progress gets Cancelled int, Stopped bool; JSON "cancelled", "stopped"
```

## Paths

1-12 from the look from outside (2026-12-29, Sonnet 5.6, 45,000 tokens, 11 s), 13-18 found while trying.

| # | Path | Closed by |
|---|---|---|
| 1 | Accepted, answer lost, asked too early or without an answer, closed "failed" | Rows 12-16; more than 60 s in the network: S2 |
| 2 | A slow request is overtaken by the next attempt | Provider: key checked and stored in one step (09); row 24 |
| 3 | Permission withdrawn between two tries | Rows 11, 24 |
| 4 | The wait of a 429 is known to one worker, lost on a restart or shortened by a later one | Rows 5, 6 |
| 5 | A burst after the wait | Rows 5, 24: slots go on one by one |
| 6 | Questions and retries beside the limit | Rows 15, 24 |
| 7 | A stop while messages are leased | Rows 18, 19 |
| 8 | A message on its way at the stop comes back with 503 or 429 | Row 19 |
| 9 | A late result overwrites a newer one | Ticket 10, `TestALateResultIsNotWritten` |
| 10 | `Retry-After` of hours | Not closed: the channel waits as long as it is told, messages already tried end with their hour. A bound comes after Wednesday (S4) |
| 11 | 401 or 404 for everybody | "Failed" with its reason, as decided in `DECISIONS.md`; one with an earlier unknown attempt is asked for first: row 9 |
| 12 | The answer of the stop is lost; an old tab | Rows 20-22 |
| 13 | The stop cancels a message whose result arrives at that moment | Row 18: only `queued` |
| 14 | A clock set back puts a question or a wait hours ahead | Rows 3, 6, 14 |
| 15 | Go repeats a question by itself, without a slot | Row 15 |
| 16 | A message never sent uses up its hour while it waits | Row 8: the hour begins with the first request that left |
| 17 | A 404 of something in between counts as "no record" | Row 13 |
| 18 | A 4xx after an attempt that arrived: "failed" | Row 9 |

## Test scope

**Status:** approved by the user (2026-12-29), with S1-S5 as answered below.

| # | Case | Expected | Basis |
|---|---|---|---|
| **B1. Tried again** | | | |
| 1 | 500, 503, timeout, cut, no connection, 200 of another shape; the 1st to 12th time | Wait 2-3 s, 4-6 s ... 200-300 s; not always the same; others are sent meanwhile | Growing wait |
| 2 | Restart, or a worker killed, while messages wait | Sent at their time by the other | Not lost |
| 3 | A wait of 1 s, 5 min; clock 1 h forward and back | Not before its time, never stuck | Path 14 |
| **B2. 429** | | | |
| 4 | Seconds, date, with the clock of the worker 1 h ahead and behind; no `Date`; 0, negative, past, empty, words | The wait as in the design | Criteria 1-3 |
| 5 | 4 senders, a 429 on one channel; again while it waits, shorter and longer; a restart | No slot before the end, none for anybody; the other channel goes on; afterwards at most 100 a second | Paths 4, 5 |
| 6 | Clock 1 h forward and back during the wait | Goes on after at most one more wait | Path 14 |
| 7 | The provider stands still for 1 s and refuses what waited | Sent within seconds | Path 13 of 10 |
| **B3. The end** | | | |
| 8 | 59 and 61 min since the first request; since the lease only; 429 all the time | Sent; not sent; sent; ended | Hour; path 16 |
| 9 | 400, 401, 403, 404, 409, 422 at the first try, and after a lost answer | `failed` with the reason, one request; asked first | Path 18 |
| 10 | The permanent refusal of the provider | `failed`, never sent again | 4xx |
| **B4. Asked before it is closed** | | | |
| 11 | Withdrawn after a lost answer, 503, crash, 429, 4xx | Not sent again; asked, after a 429 `skipped` at once | Permission |
| 12 | Answer accepted, refused, no record | `sent`; `failed`; `skipped`, `cancelled` or `failed` by the cause | Rule 6 |
| 13 | 503, timeout, cut, 404 of another body, 200 of another shape | No answer: asked again; after 70 min `uncertain` | Path 17 |
| 14 | 9 and 11 s after a 503, 59 and 61 s after a cut, a crash; clock back | Not asked before 10 s; "no record" counts after 60 s | Path 1 |
| 15 | Questions and messages at once, 4 senders, network still for 1 s | At most 100 in any second together; one request for each question | S1; path 15 |
| 16 | Requests given up arrive 14 s after the stop | `sent` | Path 1 |
| **B5. Stop** | | | |
| 17 | Not approved, unknown, running, completed, twice, 20 at once | 409, 404, 200; one row; the time of the first stays | Stop |
| 18 | At the moment of a take, a result, a slow commit | Nothing accepted says "cancelled" | Path 13 |
| 19 | Messages queued, taken, waiting for their slot, on their way (200, 503, 429, cut), waiting after a 429 and after a 503 | No request after a check that sees the stop; the real result; another campaign goes on | Rule 3; paths 7, 8 |
| 20 | As the app, the worker and the owner: remove or change a stop, start again; rights of both roles | Refused | No resuming |
| **B6. The marketer sees it** | | | |
| 21 | Button only while messages are not final; the question says that sent messages cannot be recalled; no; yes | Nothing without the yes | Criterion |
| 22 | Answer of the stop lost, refused; stopped in another tab; completed meanwhile | The page shows what is true a second later | Path 12 |
| 23 | Being stopped, stopped, "iptal edildi", every state | The numbers add up; "tamamlandı" if nothing was cancelled | |
| **B7. Chaos test** | | | |
| 24 | From the brief (request and approval repeated, also at once) to the end: 3 worker processes, default errors raised, one killed, permissions withdrawn, a stop of one of two campaigns | The six rules, provider's records against the database; every event counted | 16 |
| 25 | Deduplication, permission check, limit switched off, each | The test fails | 16 |
| 26 | `make test` with a fixed seed; `make test-chaos` with many | A seed that fails is printed; nothing is repeated | 16 |
| **B8. Compose** | | | |
| 27 | `docker compose up`, default rates, a brief to the end, a stop | By hand | Default rates |

- **Mutation list:** a fault for every rule of B1-B5.
- **By the main session:** planted faults in the order check - slot - question, in the stop and in the chaos test.
- **8 behaviors.** B5 and B6 change `api`, `db` and the page; the others only the worker and `db`.

**Approved tests that contradict the new criteria** (seen by running all of them against the prototype), S3:

| Test | Why |
|---|---|
| `TestWhatEachAnswerMakesOfTheMessage` | 401 and 404 become `failed`, 5xx get their own outcome, the lease of 60 s becomes the wait |
| `TestWithdrawnAfterAnAttemptThatMayHaveArrivedIsUncertain`, `TestCheckIsUnsureWhenAnEarlierAttemptMayHaveArrived` | Asked instead of "uncertain"; after a refusal asked also with permission |
| `TestFinishWritesTheResultOfTheHolder` | Not final: the wait instead of the lease |
| `TestThePlaceIsFreeAfterEveryAnswer` (429) | The channel waits now |
| `TestNeverMoreThan100ASecondWhenRequestsGivenUpArriveLate`, `...WhenCutRequestsArriveLate` | They wait for exactly one request for each message; retries add copies: at least one for each message, and every request more is the repeat of an attempt without an answer (this condition was not tried in the prototype). The limit in them stays |
| `TestTheContentOfAnApprovedMessageCannotBeChangedByTheOwner`, `TestTheWorkerHasOnlyTheRightsOfSending`, `appRights` | The new column and the new table |

**Questions**

| # | Question | Proposed answer, and the user's |
|---|---|---|
| S1 | Does `GET /messages/{key}` count for the limit? | Yes, on our side: a slot and a place like a message. Tried: 96 against 387 in a second. The mock goes on not counting it (09). **Approved** |
| S2 | When does "no record" count, if a request got no answer at all? | After 60 s. Tried: 10 s closes 20 of 20 wrongly, 60 s none. Later than 60 s stays a hole under "After Wednesday". **Approved**; the user wants the case written down as a limitation |
| S3 | May the tests above change, each in a commit with `Test-Change-Approved`? | Yes, only in what the table says. **Approved** after the user saw the old and the new form of each: as the change of tests that contradict what was newly agreed, not to make them fit the code. The name `unavailable` and the column `waiting` come from the design, not from a criterion; the user was told |
| S4 | How long is asked, and how long can a 429 stop a channel? | 70 min after the first request (tried): **approved**. 1 h (not tried): **after Wednesday** |
| S5 | The clock jumps forward by an hour, as when a laptop with Docker wakes up: messages with one failed try become "failed" | Leave it: the criterion says 1 hour, and the screen tells the truth. Tried: about 30 of 1,200. **Approved for now**; it comes into the scope if time is left |

## Matrix

Before the code: `row N` is a row of the test scope and gives way to the name of its test.

| Action | Twice | At once | Answer lost | Cut off | Slow database | Restart | Clock moved | Stale data | At the limit |
|---|---|---|---|---|---|---|---|---|---|
| Result with a wait: `UPDATE messages`, `UPDATE attempts` | row 19 | row 18 | tried: 2% of changes 1.5 s, 3 runs, all true | row 2 | row 18 | row 2 | row 3 | row 8 | row 1 |
| 429 for the channel: `UPDATE send_slots` | row 5 | row 5 | row 7 | row 5 | row 5 | row 5 | row 6 | row 5 | row 4 |
| Question: `GET /messages/{key}` | row 13 | row 15 | row 13 | row 13 | row 14 | tried: worker killed, 23 open attempts, all true after 105 s | row 14 | row 11 | row 15 |
| Stop: `POST /api/campaigns/{id}/stop`, `INSERT INTO campaign_stops` | row 17 | row 17 | row 22 | row 18 | row 18 | row 2 | none: the time of a stop is only shown, nothing is compared with it | row 22 | tried: 10,000 messages, 79 ms |
