# 12: Errors, retry and stopping

**What to build:** When the provider gives an error, each message is retried in the way that suits the error or closed with its reason; no message is left hanging. The marketer can stop a running send for good.

**Blocked by:** 10 (Sending within the rate limit)

**Status:** done

**Estimate:** 4 h, 80 min of them the user (2.5 h and the 1.5 h of 16). **Actual:** about 6.5 h by the counter, which includes most of about 3 h in which the machine slept

**Way of working (user, 2026-12-28): critical, not to be forgotten or cut.** Tests by one subagent and code by another, planted faults and the blind check stay, whatever is made leaner elsewhere.

- [x] On 429, `Retry-After` is applied in both formats and all workers of that channel wait; the other channel is not affected
- [x] The wait of a `Retry-After` date is the date minus the `Date` header of the same answer, never less than 1 s, so that a clock of the worker that differs from the one of the provider does not matter. Tested with a worker clock an hour ahead and an hour behind. Without a usable `Date` header the clock of the worker is used, with the same 1 s at least
- [x] A missing or malformed `Retry-After` falls back to a safe default wait
- [x] 5xx, timeouts and dropped connections are retried with a growing wait and random jitter: from 2 seconds to at most 5 minutes
- [x] The time of the next attempt is in the database; the worker sends other messages meanwhile, and a restart does not lose it
- [x] Other 4xx are not retried; the message becomes "failed" with its reason
- [x] Attempts end 1 hour after the first one; nothing exceeds this, 429 included
- [x] A message that was accepted but whose connection dropped is retried, and the provider records a single delivery
- [x] If permission is withdrawn for a message with an unknown result, it is not sent again; its state is queried. If accepted it becomes "sent", without a record "skipped", without an answer "uncertain"
- [x] A message with an unknown result whose retry time has run out is also queried before it is closed
- [x] The state of a message is queried only when no request for it can still be on its way (path 4 of 09): no earlier than 10 s after the attempt was sent, also when the connection dropped at once or another worker took the message over. Tried in 09: asked after 1 s the provider says "no record" and delivers later
- [x] A message that 10 would close as "uncertain" is first asked for at the provider, and one that is tried without end in 10 ends after the hour (paths 9 and 10 of 10)
- [x] After the provider stood still for a second, what it refused with a 429 is sent within seconds, not at the end of the lease (path 13 of 10: 60 of 1,060)
- [x] Compose runs the provider with the default error rates of `DECISIONS.md` again
- [x] The README names the limitation of S2: a request that arrives more than 60 s after it was sent

Stopping (from 14):

- [x] Before stopping, the screen says clearly that sent messages cannot be recalled and asks for confirmation
- [x] Waiting messages become "cancelled"; no check made after the stop is recorded results in a send
- [x] Messages on their way to the provider are closed with their real result
- [x] Messages with an unknown result are not sent again; their state is queried
- [x] A repeated stop has no effect; a stopped campaign cannot be resumed
- [x] The mutation list is extended with the rules of this ticket and `make test-mutation` passes

From 16, the chaos test (merged on 2026-12-28). It is never cut:

- [x] The six rules in `DECISIONS.md` are checked without tolerance
- [x] The outcomes are read in their widest wording: messages delivered in a second are counted, not only requests let through (117 against 100 in the review of 09)
- [x] The check rests on comparing the provider's records with the database, not on worker counters
- [x] Every type of error, a worker crash, a withdrawn permission and a stop are counted as having really happened; the test fails if one is missing
- [x] The test is shown to fail when the provider's deduplication, the permission check and the rate limit are each turned off
- [x] `make test` runs it with a fixed seed, `make test-chaos` runs many rounds with different seeds; a seed that finds an error is printed
- [x] A failed test is not retried automatically
- [x] The test starts at the brief: the same brief request and the same approval are repeated, also at the same time, and each person still gets one message per channel

## After Wednesday

Edge cases of critical topics that may wait until the limit of the plan starts again (user, 2026-12-29).

**Taken over by ticket 24** (done, 2026-12-30): its design, tests and "Left open, accepted by the user" say how each of the nine cases below ended. The boxes stay as they were written.

- [ ] From 10: something on the way cuts connections one by one, keeps the requests and passes them on together: a hole. Three cut every 2 s for 14 s, 21 kept: 109 arrived in a second. Up to 4 for every look of about 1.6 s are not counted
- [ ] A request given up stays in the network for more than 60 s after it was sent and then arrives, while its message was closed as "skipped", "cancelled" or "failed" because the provider had no record: a hole (rule 6). Tried with a closing after 10 s: 20 of 20 such messages were closed wrongly; with 60 s 0 of 20. Longer than 60 s itself is `UNTRIED: possible hole`. The user lets it wait (2026-12-29); it is a limitation in `DECISIONS.md`, and the 60 s change if the trials after Wednesday say so
- [ ] A `Retry-After` of hours, or a wrong one far in the future, stops its channel for as long as it says: `UNTRIED: possible hole`. The AI proposed at most 1 h without having tried it; the user put it after Wednesday
- [ ] While a channel waits for a 429, questions wait too: after a stop the page would say "durduruluyor" until the wait is over. Short waits are meant so; one of hours is `UNTRIED: possible hole`, with the bound above

**Clock jumps, one topic (user, 2026-12-29):** solved together once the process works from end to end, and not brought to the user one by one before that. A new case is added here and to "Clock jumps" in the README.

- [ ] A hole (rule 6), S6: more than about 50 s ahead while an unanswered request is in the network. Tried with 2 min: 5 of 5 closed as `skipped`, then accepted. Idea, not tried: the workers compare the clock of the database with their own and count the 60 s again after a jump
- [ ] From 10: more than 60 s ahead while given-up requests are counted: the count ends at once (tested), and what arrives then is not counted. Whether more than 100 messages, not only requests, can arrive is `UNTRIED: possible hole`
- [ ] S5: an hour ahead: messages with one failed try end as "failed" (about 30 of 1,200)
- [ ] From 09: set forward, with providers on different machines: more than 100 together; set back, while a channel is full: shut until the clock has caught up
- [ ] From 04: set forward by more than 70 s while a segment or a text is prepared: the attempt is over and its result is not taken, a paid call for nothing. Tried in 04 with the end of the attempt moved by 80 s: "Yarıda kaldı", the answers of the marketer stay and "Tekrar dene" uses them. Set back by an hour: the result is taken; if the process dies meanwhile, "Tekrar dene" opens only when the clock has caught up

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

**429.** The channel waits (`blocked_until`), the message is due at once. A slot is not given before. The longer of two waits counts. A clock set back starts the wait again (`blocked_at`). Seconds, or the date minus the `Date` of the same answer; at least 1 s, 5 s without a usable value. No upper bound until after Wednesday (S4), but a number too large for the type is the longest wait, never a short one.

Added after the review of the tests of B1 and B2 (2026-12-29):
- The wait of the channel is written before the result of the message, again and again while the database fails and the lease lasts. So nobody can take the message while the channel does not wait yet.
- While a channel waits, nothing of it is taken, and what a worker holds without having sent it goes back: outcome `not_sent`, due at once. Else its lease would end without a result, which counts as "may have arrived" and starts its hour.
- "Without a result" (n of the wait, the hour, the question) are attempts with the outcome `unknown`, `unavailable` or none; a connection that was never made stays `unknown`, as in 10. A 429, `not_sent` and a question do not count.
- With permission, within the hour and not stopped, a message is sent again without a question.
- No permission and nothing that may have arrived stays the verdict `NotPermitted` of 10; `Close` is for the other causes. So no further approved test changes.
- After a crash the request may have left until 49 s after the lease began (11 s of it must be left), so "no record" counts 109 s after that, and it is asked from 60 s on.
- Questions have a growing wait of their own, by the number of questions without an answer.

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
| 19 | The database fails, or the worker dies, between a 429 and the wait of its channel: the others go on sending | Row 5a |
| 20 | A `Retry-After` too large for the type becomes a short wait | Row 4a |
| 21 | A wait longer than a lease: a message never sent looks as if it may have arrived, and its hour begins | Row 5b |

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
| 4a | `Retry-After` of 10 to 30 digits, a date in the year 9999 | The channel waits, for more than a day | Path 20 |
| 5a | The wait cannot be written for some seconds; the worker is gone right after it | No result of the message before the wait is written; then both | Path 19 |
| 5b | A channel waits while messages are held, and for longer than a lease | Nothing is taken, what is held goes back as `not_sent`; afterwards sent, not asked for, the hour not begun | Path 21 |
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
| 13a | Every question gets a 429, 69 and 71 min after the first request | The channel waits each time; asked again before 70 min, `uncertain` after | Path 17; found in the review of B4: it stayed `sending` for ever (tried: 12 questions in 12 s, 71 min after the request) |
| 14 | 9 and 11 s after a 503, 59 and 61 s after a cut, a crash; clock back | Not asked before 10 s; "no record" counts after 60 s | Path 1 |
| 15 | Questions and messages at once, 4 senders, network still for 1 s | At most 100 in any second together; one request for each question | S1; path 15 |
| 16 | Requests given up arrive 14 s after the stop | `sent` | Path 1 |
| **B5. Stop** | | | |
| 17 | Not approved, unknown, running, completed, twice, 20 at once | 409, 404, 200; one row; the time of the first stays | Stop |
| 18 | At the moment of a take, a result, a slow commit | Nothing accepted says "cancelled" | Path 13 |
| 19 | Messages queued, taken, waiting for their slot, on their way (200, 503, 429, cut), waiting after a 429 and after a 503 | No request after a check that sees the stop; the real result; another campaign goes on | Rule 3; paths 7, 8 |
| 19a | A 503 or no answer whose result is written after or during the stop | Due at once, not after up to 5 min; the wait before a question stays | Found in the review of the tests of B5 |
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
| S6 | **Hole**, found in the review of B4: the clock of the database jumps ahead by more than about 50 s while a request without an answer is still in the network. Tried with 2 min: 5 of 5 closed as `skipped`, then accepted by the provider | The AI proposed to leave it until after Wednesday as a limitation of its own. **Changed by the user (2026-12-29):** all clock jumps under one limitation, solved together once the process works from end to end |
| S7 | `places_test.go:251`, `:321`, `:367` wait for the moment "sending 10, sent 20". Since B1 the first 10 are tried again after 2-3 s, so that moment lasts about 10 ms, and the test fails although all 30 are sent (seen: "sent 30"; 3 of 8 runs under load) | Wait until at least 20 are sent; all other checks stay. **Approved (2026-12-29)**; the three tests passed 12 times in a row afterwards |
| S8 | Tried in the browser: after the approval the page and the list go on saying "Hazır", also while sending, stopped and completed (so since 08) | 13 gets the criterion that page and list say "Gönderiliyor", "Durduruluyor", "Durduruldu" or "Tamamlandı". **Approved** |

## Matrix

| Action | Twice | At once | Answer lost | Cut off | Slow database | Restart | Clock moved | Stale data | At the limit |
|---|---|---|---|---|---|---|---|---|---|
| Result with a wait: `UPDATE messages`, `UPDATE attempts` | TestAWaitingMessageTakesNoSecondResult | TestAStopAtTheMomentOfAResult | tried: 2% of changes 1.5 s, 3 runs, all true | TestLoginChaos | TestAStopAtTheMomentOfAResult | TestAWaitingMessageIsTakenAtItsTimeByAnotherSender | TestAWaitingMessageWhenTheClockOfTheDatabaseJumps | TestTheHourBeginsWithTheFirstRequestThatLeft | TestTheWaitGrowsWithEveryFailedAttempt |
| 429 for the channel: `UPDATE send_slots` | TestTheLongerOfTwoWaitsCounts | TestAChannelThatWaitsGetsNoRequestWhileTheOtherGoesOn | TestTheWaitIsWrittenBeforeTheResult | TestTheWaitIsWrittenBeforeTheResult | TestTheWaitIsWrittenBeforeTheResult | TestASenderStartedDuringAWaitKeepsIt | TestAWaitWhenTheClockOfTheDatabaseJumps | TestAChannelThatWaitsGivesBackWhatIsHeld | TestARetryAfterTooLargeIsALongWait |
| Question: `GET /messages/{key}` | TestAQuestionIsOneRequest | TestQuestionsAndMessagesTogetherStayWithinTheLimit | TestAQuestionWithoutAnAnswerIsAskedAgain | TestAQuestionWithoutAnAnswerIsAskedAgain | TestWhenTheProviderIsAskedAndWhenNoRecordCounts | tried: worker killed, 23 open attempts, all true after 105 s; TestLoginChaos | TestAQuestionWhenTheClockOfTheDatabaseWasSetBack; forward: a hole, S6, tried: 5 of 5 | TestWhatCannotHaveArrivedIsSkippedWithoutAQuestion | TestQuestionsAndMessagesTogetherStayWithinTheLimit |
| Stop: `POST /api/campaigns/{id}/stop`, `INSERT INTO campaign_stops` | TestTheStopEndpoint | TestTheStopEndpoint | CampaignStop.test.ts | TestAStopAtTheMomentOfATake | TestAStopAtTheMomentOfATake | TestLoginChaos | none: the time of a stop is only shown, nothing is compared with it | CampaignStop.test.ts | tried: 10,000 messages, 79 ms |

## Test report

Checked by the main session: `make test` passes at `323303e` (183 tests of the page, the chaos test with its fixed seed); after it only three waits of `places_test.go` changed, whose tests passed 12 times in a row and ran again in the mutation list. The whole list at `aac4587`: 623 of 624 faults caught; the one left has no effect (below) and is off the list. `make test-chaos` with 4 new seeds passes, at most 86 in a second. Blind check: 24 tests, no failure.

`red` means that the main session saw the test fail on an assertion at its `test:` commit; `planted` that it fails with the fault put into the code. Files without a folder are in `internal/db`; `s/` is `internal/sending`, `page` is `web/src/views/CampaignStop.test.ts`.

**Not covered**

| Case | What the marketer / the person would experience | Tried | Why no test |
|---|---|---|---|
| **A hole the user let wait:** a request without an answer arrives at the provider more than 60 s after it was sent | The page says "atlandı", "iptal edildi" or "gönderilemedi"; the person gets the message all the same, once | Arriving 14 s late, closed after 10 s: 20 of 20 wrong; closed after 60 s: 0 of 20. A delay beyond 60 s only through the clock (next row), which the code cannot tell from it: 5 of 5 wrong | Every finite time leaves such a case. README |
| **Clock jumps, one topic, solved together later (user):** the list is in the README and under "After Wednesday" | As there | 2 min ahead: 5 of 5; 1 h ahead: about 30 of 1,200 "failed"; 61 s ahead ends the count of late requests | The user decides on all of them together |
| **A hole the user let wait:** `Retry-After` of hours, or a wrong one | The channel stands still as long; a stop stays "durduruluyor" meanwhile | A year 9999 and 30 digits: the channel waits for more than a day (s/waiting_test.go:25). 20 s and a stop: 2 messages stay "sending" until the wait is over | No bound was agreed (S4) |
| A request leaves up to 25 ms before its slot (planted, no test and no chaos run notices) | Nothing: the limit holds | The bound counts 1 s + 25 ms of slots; most in a second 97 | No effect on anybody |
| The result of a 429 is written although the wait of the channel could not be (planted, no test notices) | Nothing | The wait kept from being written for 70 s, with and without the fault, also with a take of 1 s: the same, sent once by the second attempt | It happens only when the lease is over or the worker ends, and then the result is refused as well |
| Permission withdrawn, or a stop, while the request is on its way | The person gets that one message | On its way at the stop: the real result is shown (s/stop_test.go:54) | Cannot be called back; the question before the stop says so |
| 408 is final like every other 4xx | "gönderilemedi" although a second try might succeed | By the blind check: `failed`, one request | The criterion says so; the mock provider sends none |
| The page on a real phone; Shift+Tab from "Vazgeç" to "Evet, durdur" | Something may be cut off or hard to reach | A frame of 400 px: nothing cut off. Real keys: the question opens with the focus on "Vazgeç", Enter there leads back to the button | 19 has the browser test |
| Another tab stops while the question is open | The question goes away without a sentence, the focus with it | Seen in the browser within 1 s | Small; nothing wrong is said or done |

**Closed by hand or by another ticket**

| Case | Where and how |
|---|---|
| "Durum: Hazır" after the approval, also when stopped or completed | 13, with a criterion |
| Row 27, compose with the default rates | By hand in the browser: 6 campaigns, 8,903 messages, all totals right, at most 89 requests in a second. By a script: 2 campaigns, 3,260 messages; the 2,447 "sent" are exactly the 2,447 accepted keys, none twice; the stopped one final after 10.3 s |

**Covered**

| File:line | Row | Case and expected result | Known by |
|---|---|---|---|
| s/retry_test.go:91, 108, 148, 178 | 1 | 500, 503, timeout, cut, no connection, odd 200: 2-3 s up to 200-300 s, not all the same; others are sent meanwhile | red |
| retry_test.go:42, 63, 93; s/retry_test.go:191 | 2, 3 | Taken at its time and not before, by another sender too; never stuck after a clock jump | red |
| pins_test.go:14 | 1 | A waiting message takes no second result | planted |
| s/block_test.go:22; s/waiting_test.go:25 | 4, 4a | `Retry-After` in both forms, worker clock 1 h off, missing, odd, far too large | red |
| block_test.go:44, 69, 97, 121, 157; waiting_test.go:11; s/block_test.go:106, 168 | 5, 6 | No slot and no take while a channel waits; the longer wait counts; no bunch after it; the other channel goes on; a new worker keeps it | red |
| s/waiting_test.go:64, 106 | 5a, 5b | The wait is written before the result; what is held goes back unsent | red; planted |
| s/block_test.go:194 | 7 | What a provider refused after standing still is sent within seconds | red |
| s/end_test.go:93, 135, 153; pins_test.go:32 | 8 | The hour begins with the first request that left; nothing leaves after it | red; 32 planted |
| s/end_test.go:173, 199, 265 | 9, 10 | 4xx final after one request; asked first after a lost answer | red |
| s/ask_test.go:27, 51, 76, 128, 444; decision_test.go:131, 167 | 11, 12 | Not sent again without permission; accepted "sent", refused "failed", no record by the cause | red |
| s/ask_test.go:159, 214, 249; s/limited_question_test.go:12 | 13, 13a | No answer or only 429: asked again, "uncertain" after 70 min | red |
| decision_test.go:56, 106; s/ask_test.go:270, 405; pins_test.go:42 | 14, 16 | Not asked before 10 s; "no record" counts after 10, 60 or 109 s; late arrivals end as "sent" | red; 42 planted |
| s/ask_test.go:301, 346; s/pins_test.go:12, 41 | 15 | A question is one request, follows no redirect, leaves on no late slot; with messages at most 100 in a second | red; 12 and 41 planted |
| stop_test.go:45, 116, 219, 261, 300; pins_test.go:73; internal/httpapi/stop_test.go:47 | 17, 18, 20 | Refused, repeated, 20 at once; at the moment of a take or a result; cannot be undone; a completed one is not stopped | red; 73 planted |
| s/stop_test.go:54, 163, 214; stop_wait_test.go:15 | 19, 19a | Nothing is sent after the stop is seen; the real result; a failed send is due at once; the other campaign goes on | red |
| role_test.go:81; worker_role_test.go:43, 94, 148 | 20 | Rights of both roles on the new table | red |
| page:105-296 | 21-23 | Asked first; lost answer, refusal, another tab; the numbers and sentences of a stopped campaign | red; 248 planted |
| internal/chaos/chaos_test.go:33 | 24-26 | From the brief to the end under every error; six rules against the records of the provider | planted by the main session: deduplication off (81 got a message twice), permission check off (36 left without permission), limit off (119 and 133 in a second); six more by the subagent |

## Comments

- 2026-12-29, found in the browser (default error rates, 6 campaigns, 8,903 messages; every total added up, most in a second 89): S8. Smaller, not fixed: a tab that was open before the approval still offers "Onayla" (pressing it sends nothing again and shows the true state); the warning about similar campaigns does not say that one was stopped; if another tab stops the campaign, the open question goes away without a word; "durduruluyor" took 11.5 s once and nothing says how long it can take. The narrow window was tried in a frame of 400 px, not on a phone.
- 2026-12-29, blind check (24 tests from the documents alone, commit `10acfab`): no failure. One test entered, for a question that is redirected. A 408 counts as "other 4xx" and ends as `failed`. A message refused with a 429 stays "sending" after a stop until the wait of its channel is over (tried with 20 s: 2 messages).
- 2026-12-29, faults planted by the main session in the order of work: the result written before the wait of the channel (caught by two tests), a question that follows a redirect (caught by the new test), a question that leaves on a late slot (**not caught**: it got its test and a line in the mutation list, and is caught now).
- 2026-12-29, the whole system with the default rates, by a script: 1,651 and 1,609 messages, the first campaign stopped after 6 s and final 10.3 s later, the second final after 27.3 s. The 2,447 messages "sent" here are exactly the 2,447 keys the provider accepted, none twice.

## Handoff

- **Next:** 04, critical. Its `## Draft` is older than 05, 10 and 12: check it against the code, then replace it by the scope.
- **Wait here, under "After Wednesday":** a request later than 60 s, a `Retry-After` of hours, cut connections kept by the network, and all clock jumps as one topic. The user does not want clock cases one by one: add new ones to the list and go on.
- **For 13:** the criterion about "Hazır" (S8); a tab opened before the approval still offers "Onayla"; the page has no word for how long "durduruluyor" takes (10 to 12 s seen).
- **For 13, numbers:** `attempts.outcome` has the questions too (`found`, `no_record`, `no_answer`) and `not_sent`; only `unknown`, `unavailable` and `rate_limited` are errors of a send.
- **For 20:** `docker compose up` on an old volume sends what was approved before; the README says so.
- **A new outcome of an attempt** has to enter the lists in `Check` (`internal/db/check.go`): one that is missing there counts as "may have arrived".
- **Methods that worked:** one fault planted for each hand-over between two parts (it found the question on a late slot); comparing keys here and at the provider by a script instead of by eye.
- **To avoid:** removing the data of a trial before its comparison was read; a run while the Mac may sleep (`caffeinate -i -s`); waiting with `pgrep -f` for a text that the own command contains.
