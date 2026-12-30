# 24: Late requests and clock jumps

**What to build:** The holes that were left under "After Wednesday" in 12 are closed: requests that arrive late, a wrong `Retry-After`, and a clock that jumps.

**Blocked by:** nothing. Critical: two subagents, matrix, planted faults and blind check (`CLAUDE.md`, "How a ticket is carried out")

**Status:** done (approved by the user on 2026-12-30)

**Estimate:** 4 h, 30 min of them the user (proposed; 12 took about 3.5 h without the sleep of the machine). **Actual:** about 7 h 25 min of work until the presentation, by the reminder of the hook

- [x] Every case under "After Wednesday" in `12-errors-and-retry.md` is closed with a test, or the user accepts what is left. The cases and what was tried stand there and are not repeated here
- [x] "Sending" and "Clock jumps" in the README's known limitations say what is still true

## Prototypes

One round, 2026-12-30, in copies outside the repository: the code of `main` as it is, and with the design below. Real provider code, PostgreSQL 17.12, two senders, clocks moved for the workers through `search_path`.

| Tried | `main` | Design |
|---|---|---|
| 5 requests stay in the network, the permission is withdrawn, they arrive after 75 s; no clock jump | **"skipped" 5, delivered 5** (closed after 60 s) | "skipped" 5, delivered 0; closed after 3 s |
| The same, the clock 2 min ahead | **"skipped" 5, delivered 5** | delivered 0 |
| The same, the clock 2 h back | **"skipped" 5, delivered 5** | delivered 0 |
| Clock 1 h ahead in the middle of 600 messages, every 7th request a 503 | **41 "failed"** | 600 "sent" |
| `Retry-After` 8 s, clock 1 h ahead after 1 s | **next request after 1.0 s** (new case) | after 7.5 s |
| `Retry-After` 3 h, then a stop | channel waits 3 h, **10 messages stay "sending"** | waits 1 h; all 30 "cancelled" within 10 s |
| 20 requests given up, clock 5 min ahead, they arrive as a stall ends | **103 requests in a second** (88 messages) | 97 (77) |
| 3 connections cut every 2 s for 14 s, 21 requests kept and passed on together | **103 requests in a second** (90 messages; 109 in ticket 10) | 99 (89) |
| Speed with 1% of the connections cut | 87 a second | 87 a second |
| Sent to one provider and cancelled at another at the same moment, 300 keys | - | 7 accepted, 293 cancelled, never both |
| Provider full, its clock 1 h back | shut until the clock has caught up (09) | open after 1.1 s |
| Preparation by the LLM, clock 80 s and 1 h ahead | attempt over, the paid result is lost | attempt goes on |
| All processes away for a day, then two start; one starts beside another | - | the clock has caught up after 2.5 s; no jump |

## Design

**1. Cancelling instead of asking.** `POST /messages/{key}/cancel` at the provider: in one step, a key with a record is told as it is ("accepted", "refused"); a key without one is recorded as "cancelled" for good, and a request that arrives later gets 410 and delivers nothing. The worker calls it where it asks today. No time has to pass before "no record" counts, so the 10, 60 and 109 s go. A 410 to a message counts as cancelled only with the provider's own body; any other 410 stays "failed" (`TestA4xxIsNotTriedAgain`). Once a cancel may have left, the message is not sent again, also if the permission comes back. The price: it assumes a provider that can do this, as the question by key did.

**1a. "Belirsiz" while it is not known** (user, 2026-12-30; `DECISIONS.md`, "Permission outranks retrying"). Today an open message counts as waiting on the page, whatever became of its requests. It counts as "belirsiz" as soon as an earlier request may have arrived (no answer, cut, 5xx, crash) and until a definite answer. The campaign is not completed meanwhile. Only the answer "cancelled" makes "atlandı" or "iptal edildi"; a provider that does not know the cancel (404, 405, 501) leaves it "belirsiz".

**2. One clock for the waits, `steady_now()`** (migration 015): a row that every worker and `api` move forward every 0.3 s by the time that has passed, at most 1 s at once and never back. A jump therefore moves it by at most 1 s. Hour, waits, leases, places, late requests and the 70 s of the LLM use it; the 11.5 ms between slots and the times that are shown stay on the clock of the database. If nobody has moved it (all processes were away), the first one watches for 1.5 s and then adds the whole gap.

**3. `Retry-After`: at most 1 hour at once,** then one more try. While a channel waits, a stop closes what cannot have arrived.

**4. Every cut request counts as late for 60 s,** not only from the fifth on. It stops counting when the provider answers the retry with `Idempotent-Replayed: true` (as Stripe does): then the first one has arrived. That keeps the speed at the provider's usual 1%. A late request of a message that is still open counts beyond the 60 s.

**5. Provider:** the limit is judged by the clock of the machine; the clock of the database only for records of another boot.

## Paths

From outside 1-12 (Sonnet 5.6, 46,595 tokens, 10 s), 13-17 found while trying.

| # | Path | Closed by |
|---|---|---|
| 1 | Given up, sent again, the first one arrives hours later | Key at the provider (09); keys are never removed |
| 2 | Asked, "no record", closed; the request arrives | Design 1, rows 1-4 |
| 3 | Jump during a lease: a second worker takes the message | Design 2, row 9; the key |
| 4 | The provider forgets keys after some time | Cannot happen with ours; a limitation for a real one |
| 5 | Pacing by a clock that jumps | Slots: ticket 10; late ones: rows 9, 14 |
| 6 | Held requests arrive together | Rows 14-16 |
| 7 | Date of `Retry-After` by a wrong clock | Ticket 12; too long: row 11 |
| 8 | Jump ends or stretches a wait; a late 429 shortens it | Row 9; ticket 12, `TestTheLongerOfTwoWaitsCounts` |
| 9 | A worker stands still between check and request | Ticket 10: the slot is good for 25 ms |
| 10 | Stop while the channel waits | Row 12 |
| 11 | "Failed", then delivered, and approved again | Design 1 |
| 12 | An attempt of the LLM ended by a jump, paid twice | Row 10; a late result is refused by its attempt (04) |
| 13 | Cancelled, answer lost, permission comes back | Row 4 |
| 14 | Cancel and send at the same moment | Row 3 |
| 15 | Worker dies between cancel and result | Row 5 |
| 16 | All processes away, then started | Row 8 |
| 17 | More late requests than places | Rows 16, 26: a place whose message is open is free again after 60 s, one at a time |

## Matrix

| Action | Twice | At once | Answer lost | Cut off | Slow database | Restart | Clock moved | Stale data | At the limit |
|---|---|---|---|---|---|---|---|---|---|
| Cancel at the provider: `POST /messages/{key}/cancel`, `INSERT INTO messages`, `INSERT INTO requests` | TestCancelSaysWhatBecameOfTheKey | TestACancelAndAMessageAtTheSameTimeAgree | TestAfterACancelWithoutAnAnswerThePermissionComingBackSendsNothing, TestWhatIsNoAnswerToACancel | TestAWorkerThatDiesAfterTheCancel | TestACancelAndAMessageAgreeAlsoWithASlowCommit, TestTheLateWriteOfAMessageDoesNotPassACancel | TestAMessageWithACancelledKeyIsGone | tried: 2 min ahead and 2 h back, 0 of 5 delivered; TestLoginChaos | TestAfterACancelWithoutAnAnswerNothingIsSent | TestCancelsDoNotCountForTheLimitAndGoneMessagesDo |
| Move the clock: `UPDATE steady_clock` | TestAKeeperBesideAnotherDoesNotCatchUp | TestAWaitForTheRowIsNotCountedTwice | TestKeepTimeGoesOnAfterErrorsOfTheDatabase | TestKeepTimeGoesOnAfterErrorsOfTheDatabase | TestAWaitForTheRowIsNotCountedTwice | TestTheFirstKeeperAfterAllWereAway, TestNothingIsSentBeforeTheSteadyClockHasStarted | TestTheSteadyClockKeepsItsPaceThroughJumps | TestAStartingKeeperThatIsNotAloneAddsNoGap | none: it sends nothing |
| Late places: `UPDATE send_places` | TestArrivedFreesOneEarlierPlaceOfTheMessage | TestArrivedBesideSlotFreeAndLate | TestArrivedFreesNothingWhileAnotherRequestMayBeTheOneThatArrived | TestCutRequestsPassedOnTogetherStayWithinTheLimit | TestArrivedBesideSlotFreeAndLate | TestRequestsGivenUpThatArriveAfterAJumpStayWithinTheLimit | TestALatePlaceStaysLateThroughAJump, TestAHeldPlaceIsNotLostByAJump | TestArrivedOfAnAttemptThatIsOverLeavesTheEarlierPlaceLate, TestAPlaceFreedByArrivedIsNotTouchedByItsOldHolder | TestRequestsKeptForMinutesStayWithinTheLimitWhenTheyArrive, TestRequestsKeptWhileCampaignsAreStoppedStayWithinTheLimitWhenTheyArrive |
| Wait of the channel: `UPDATE send_slots` | TestTheLongerOfTwoWaitsCounts | TestAChannelThatWaitsGetsNoRequestWhileTheOtherGoesOn | TestTheWaitIsWrittenBeforeTheResult | TestTheWaitIsWrittenBeforeTheResult | TestTheWaitIsWrittenBeforeTheResult | TestASenderStartedDuringAWaitKeepsIt | TestTheWaitOfAChannelLastsThroughAJump | TestAStopWhileTheChannelWaitsCancelsWhatCannotHaveArrived | TestARetryAfterIsAtMostAnHour |
| End of an attempt of the LLM: `UPDATE campaigns` | TestTheSameAnswersAgainStartNothing | TestAnswersAtTheSameTimeStartOneAttempt | CampaignQuestions.test.ts | TestLoginOfTheProcessKilledAfterAnAnswer | TestAnAnswerWaitsForASlowDatabase | TestLoginOfTheProcessThatListensOnlyOnceTheClockHasStarted | TestAnAttemptOfTheModelLastsThroughAJump | TestALateResultDoesNotTouchTheAnswers | none: it sends nothing |

## Test scope

| Row | Case | Expected | From |
|---|---|---|---|
| 1 | Cancel a key: unknown, accepted, refused, cancelled, unusable; twice | "cancelled", "accepted", "refused", "cancelled", 400; the same again | Design 1 |
| 2 | A message with a cancelled key, after a restart of the provider too | 410, nothing stored | Path 2 |
| 3 | Cancel and send at once, one and two providers, slow commit | One of the two, both answers agree | Path 14 |
| 4 | 5 requests held, closed by permission, stop, refusal, hour; then they arrive. Permission back after a lost answer | Nothing delivered; never sent again | Path 2, 13 |
| 5 | Worker killed after the cancel | The next one closes it the same way | Path 15 |
| 6 | No answer to the cancel, 429, 503 | Repeated, "uncertain" after 70 min | Ticket 12 |
| 7 | The clock: forward and back by 2 s, 2 min, 1 h; two beats at once | Moves on by at most 1 s, never back | Design 2 |
| 8 | All away for a day; one starts beside another | Catches up; does not | Path 16 |
| 9 | Jumps of 2 min, 1 h, -1 h during: a lease, a wait of a message, a wait of a channel, the hour, late requests | Each lasts as long as without the jump, 1 s at most less | Paths 3, 5, 8 |
| 10 | Segment, answers and text in preparation, 80 s and 1 h ahead, 1 h back | Result is taken, no second attempt meanwhile | Path 12 |
| 11 | `Retry-After` of 59 min, 1 h, 3 h, year 9999, 30 digits | 59 min, then 1 h for all | S4 of 12 |
| 12 | Stop while the channel waits | What cannot have arrived is "cancelled" within seconds, without a request | Path 10 |
| 13 | A repeated key at the provider | Header only then | Design 4 |
| 14 | 1, 3 and 10 cut, kept, passed on together; given up, then a jump | At most 100 requests in a second | Path 6 |
| 15 | The retry says "replayed", or not | One late place less; stays | Design 4 |
| 16 | 100% cut; more late ones than places | Sending goes on, with one request a minute (changed on 2026-12-30, change 22) | Path 17 |
| 17 | 1% cut | At least 80 a second | Ticket 10 |
| 18 | Provider full, clock 1 h back and forward | Open 1 s later, never more than 100 | 09 |
| 19 | Rights of both roles on the new table | As in the migration | `CLAUDE.md` |
| 20 | Chaos test with a jump of the clock and late requests | The six rules hold | Ticket 16 |
| 21 | Page, API and `/metrics`: a message without an answer, cut, 503, after a crash; then accepted, refused, cancelled | "Belirsiz" until the definite answer, then the real state; the numbers add up to the total; not completed before | User, design 1a |
| 22 | A provider that answers the cancel with 404, 405, 501 or an odd 200 | "Belirsiz", never "iptal edildi" or "atlandı" | User, limitation |
| 24 | The hour is over, permission there: the cancel is answered "cancelled", "accepted", not at all until 70 min | "Gönderilemedi", "gönderildi", "belirsiz" for good | User, question 1 |
| 23 | Not known, permission there, campaign running | Sent again with the same key, permission and stop checked before every try; one delivery | User, case 1 |
| 25 | The question before a stop: waiting, on their way, uncertain and still tried, uncertain for good, final ones | N is the number of messages that are not final, those uncertain for good left out; the approved sentence | User, question before a stop |
| 26 | Every request is cut and kept for minutes, the messages stay open; then all arrive together | At most 100 requests in a second, none refused; then sending gets its speed back | Hole 1 of 2026-12-30 |
| 27 | A worker whose lease is over is told "replayed" because of the request of the next worker | No late place is freed | Hole 2 of 2026-12-30; the code only if the test shows the hole |

## Approved tests that would change

Shown to the user on 2026-12-30 (see `## Comments`). **P**: failed against the prototype; **R**: found by reading, because the prototype has no design 1a. `cmd`, `internal/httpapi` and `TestLogin...` of `internal/db` were not run. A change that is not listed is asked about again. `s/` is `internal/sending`, the others without a folder `internal/db`.

| # | Test | Was | Becomes | Found |
|---|---|---|---|---|
| 1 | `decision_test.go:54` `TestWhenTheProviderIsAskedAndWhenNoRecordCounts`, `pins_test.go:42` | Asked 10 s after the request; "no record" counts after 10, 60, 109 s | Cancelled at once at every age; "cancelled" counts at once | P |
| 2 | `decision_test.go:106` (clock set back) | "No record" counts within 60 s | At once | P |
| 3 | `check_test.go:129-143`; `stop_test.go`, "503 a second ago", "no answer 30 s ago" | `ask_later`; not certain yet | `ask`; certain | P |
| 4 | `stop_wait_test.go`, "no record, not certain yet", "to be asked about later" | The wait stays after a stop | Both cases go: neither result exists any more | R |
| 5 | `s/ask_test.go`, `end_test.go`, `stop_test.go`, `limited_question_test.go`, `pins_test.go`; helpers `asked`, `questions` | `GET /messages/{key}`; 404 "no record" | `POST /messages/{key}/cancel`; 200 "cancelled". Counts and final states stay | P |
| 6 | `s/end_test.go:199`, `:265` | After a 4xx that follows a lost answer: "sending", no question yet | Cancelled at once, same final state | P |
| 7 | `s/stop_test.go:214` | 5 requests that arrive 14 s after the stop: "sent" 5, delivered 5 | "cancelled" 5, delivered 0 | P |
| 8 | `s/waiting_test.go:25` | 10 to 30 digits, year 9999: more than a day | 1 hour | P |
| 9 | `s/places_test.go:343` | One cut: 0 places late | 1 until the retry is answered as a repeat | P |
| 10 | `s/places_test.go:383` | 3 cut and the provider away: exactly 3 late | At least 3: the cut retries count too | P |
| 11 | `internal/provider/edge_test.go:41` | Exactly 1 s later by the clock of the database: 429 | The same edge by the clock of the machine | P |
| 12 | `role_test.go`, `worker_role_test.go` | No `steady_clock` | Read and move it | P |
| 13 | `channel_totals_test.go:26`, `internal/httpapi/metrics_test.go:101` | A 503, then on its way again: "sending" | "uncertain"; the queue counts it as before | R |
| 14 | `stop_test.go:83` | After the stop 1 "sending", also with an earlier lost answer | 1 "uncertain" there, not completed; 1 "sending" for the others | R |
| 15 | `internal/chaos` | Every record of the provider is a delivery; events "found", "no record"; questions by GET | Records "cancelled" are none; events of the cancel. The six rules stay | P |

Found on 2026-12-30 with the tests that had been left out and design 1a in the prototype. 16-21 approved by the user on 2026-12-30, 21 in the form below that came out of its trial.

| # | Test | Was | Becomes | Found |
|---|---|---|---|---|
| 16 | `web/src/views/CampaignWatch.test.ts:180` | The text under "Belirsiz" has the word "bilinmiyor" | It has "kesin yanıt alınamadı" and "iki kez almaz" | P |
| 17 | `s/ask_test.go:405` `TestRequestsGivenUpThatArriveLateEndAsSent` | Permission withdrawn, 5 requests arrive after 14 s: "sent" 5, delivered 5 | "skipped" 5, delivered 0; the twin of 7 | P |
| 18 | `s/ask_test.go:270` `TestNotAskedWithin10SecondsOfTheRequest` | 8 s after the request: not asked before 10 s; without an answer still "sending" | Cancelled at once in both cases, "skipped" | P |
| 19 | `cmd/api`, 10 lines in 7 files (`content_ends_at`, `attempt_ends_at` against `now()`) | The test ends the 70 s by the clock of the database | By `steady_now()`; no expectation changes. 3 cases failed without it, all 113 tests pass with it | P |
| 20 | `s/places_test.go:23`, `slot_test.go` (5 calls), `place_test.go:124` | `Slot(ctx, channel)` | `Slot(ctx, channel, message)`, so that a late place knows its message; no expectation changes | P |
| 21 | `internal/chaos`: the headers passed on; `letTimePass`; the events that have to happen | `Content-Type`, `Retry-After`, `Date`; a wait is cut short after 0.2 s; no event for a late place | And `Idempotent-Replayed`; a wait is cut short 2 s after the attempt at the earliest; "late place freed by a repeat" has to happen, counted by a trigger of the test | P |

22-24 approved by the user on 2026-12-30 with the fix of hole 1; 25 only if a test proves hole 2 first.

| # | Test | Was | Becomes | Found |
|---|---|---|---|---|
| 22 | `s/late_test.go` `TestSendingGoesOnWhileEveryRequestIsCut` | After the 60 s from 20 to 80 requests | One request after the 60 s, the next one 60 s later | P |
| 23 | `late_test.go` `TestAfterTheMinutePlacesOfOpenMessagesAreTakenAgain` | 10 places at once after 60 s | One; no second one while it is held or late for less than 60 s | P |
| 24 | `late_test.go` `TestAPlaceTakenByAnotherMessageIsNotFreedByArrived` | Prepared with the other places late | Prepared without the other places; the expectation stays | P |
| 25 | `late_test.go`, 3 calls of `Arrived` | `Arrived(ctx, channel, message, own)` | With the number of the attempt; no expectation changes | R |
| 26 | `late_test.go` `TestALatePlaceOfAnOpenMessageCountsBeyondTheMinute` | The 60 s of the places pass | The lease of the decided message passes too; the expectation stays | P |
| 27 | `late_test.go` `TestAfterTheMinutePlacesOfDecidedMessagesAreAllTaken` | The same | The same | P |
| 28 | `s/late_test.go` `TestRequestsKeptForMinutesStayWithinTheLimitWhenTheyArrive` | 70 a second within 10 s after the network is back | After the leases have passed; at most 100 and none refused stays | P |

26-28 approved by the user on 2026-12-30 with the stricter rule. 29, the same day: every interval between slots in the tests of `internal/db` is 1.025 s / 85 less the late places instead of 1.025 s / 89 (the numbers are under `## Comments`).

Change 21 was tried on 2026-12-30 with change 15 in a copy of the prototype. Late places freed early:

| Chaos test | Places late | By the header | By a cancel answered "accepted" | Repeat answered before its place was late |
|---|---|---|---|---|
| Header not passed, seeds 1-5 | 670 | 0 | 9 | - |
| Header passed, seeds 1-5 | 665 | 103 | 10 | 459 |
| Header passed, a repeat waits 2 s at least, seeds 1-3 | 414 | 332 | 24 | 5 |
| The same with the new event, seed 1 | 121 | 97 | 2 | 2 |
| The same without the header, seed 1 | 100 | 0: **the test fails** | 2 | - |

So the first wording was wrong: without the header places are freed too, by the cancel. The header alone is not enough either: the test shortens the waits, and most repeats were answered before their place counted as late (it does after 1.1 s at the earliest; the real first wait is 2 to 3 s). The six rules held in all 15 rounds, at most 88 requests in a second.

What passed unchanged: `cmd/eval`, `cmd/mock-provider`, `cmd/worker`, `TestLogin...` of `internal/db`, the browser test, and `internal/httpapi` but for change 13.

**The question before a stop, approved by the user (2026-12-30), not tried yet:** "Gönderim durdurulsun mu? Henüz sonuçlanmamış N mesaj var; en çok bu kadarı iptal edilir. Sağlayıcının kabul ettiği mesajlar geri alınamaz; kesin yanıt alınamayanlar belirsiz kalır. Durdurulan gönderim yeniden başlatılamaz." N counts every message that is not final: waiting, on its way, and uncertain while the worker still tries. Those that stay uncertain for good after 70 minutes are left out, but the number under "Belirsiz" has both, so the API gives the number of open messages as well. Row 25.

## Test report

Checked by the main session with the final code (`450e46a`): `make test` passes; `make test-chaos` passes with seeds 1, 8 and 77, and 1, 6, 8, 24, 2027 and 31337 before the last two fixes. `make test-mutation` with the whole list of 955 (56 minutes): 950 caught. Of the other 5, four ran out of time because the tests of `internal/sending` take longer than the limit of 5 minutes beside five others; each is caught by its own test, run by hand. The fifth, "an open message's request stops counting with its lease", was not noticed by any test; `late_test.go:98` now fails with it 3 of 3. After it only that test and `caught.tsv` changed, so `make test` and the whole list were not run again. No blind check: left out by the user.

`red`: the test failed on an assertion at its `test:` commit. `planted`: it fails with the fault put into the code. `s/` is `internal/sending`, `p/` `internal/provider`, files without a folder `internal/db`.

**Not covered**

| Case | What the marketer / the person would experience | Tried | Why no test |
|---|---|---|---|
| **Open limit, accepted by the user:** the network keeps every request for more than about 40 minutes and passes all of them on together | Nobody gets a message twice; messages may be refused and are sent again | 45 minutes: 105 kept, 106 in a second, 6 refused, before the margin | No pace closes it once more than 100 are kept |
| **Open limit, accepted by the user, now with a larger number:** the network keeps the first request of messages whose repeat gets through. A sent message stops counting a minute after | Nobody gets a message twice: what arrives late are copies | Minutes sped up, the first request of every message kept and repeats passed: 194 kept after 8 minutes, 20 to 30 more each minute, **258 in a second**; accepted before with 107 | To count them for longer would slow down every channel at the usual 1% of cut connections |
| **Open limit, decided by the user:** the server of the database crashes while the network stands still, and the places of the requests on their way are lost | As above | 26 crashes: no place lost. All 10 taken away by hand: 102 to 103 in a second, 2 to 3 refused | README |
| `Arrived` is told after the result instead of before it (planted, no test notices) | A channel may be slower for a while | By hand in the code and all tests of the package: none fails. What it does to the speed was not measured | A place only stays late for longer; left out with the approval of the user to write no more tests |
| `Arrived` does nothing, or a cut place is freed instead of late, in the chaos test | - | Both planted: only the count of the test notices, not one of the six rules | `late_test.go` and `s/late_test.go` notice both |
| After a long cut with many cancelled messages the channel is slower for up to 40 minutes | Sending takes longer | About 24 a second by calculation, not measured | The price of the fix |
| `TestASilentHolderDoesNotKeepTheRow` failed once under load | - | 8 of 8 alone, and in every `make test` since | The reason is not known |

**Covered**

| File:line | Row | Case and expected result | Known by |
|---|---|---|---|
| p/cancel_test.go:86, 152, 177, 196, 247 | 1, 2 | A key cancelled, accepted, refused, unusable, twice; a message with a cancelled key gets 410, after a restart too | red |
| p/cancel_test.go:323, 361, 390, 409 | 3 | Cancel and message at once, two providers, slow commit: one of the two, both answers agree | red |
| s/cancel_test.go:24; s/ask_test.go:270, 398; s/stop_test.go:214 | 4 | Held requests arrive after the end by permission, stop, refusal, hour: nothing delivered | red |
| s/cancel_test.go:59; cancel_test.go:15 | 4 | After a cancel without an answer nothing is sent, also when the permission is back | red |
| s/cancel_test.go:94, 142, 227, 262, 303, 387 | 5, 6, 22, 24 | Worker killed after the cancel; what is no answer to it; 410 with and without the provider's own body; after the hour the cancel decides | red |
| s/cancel_test.go:322, 351 | 23 | Sent again with the same key, permission and stop checked before every try, one delivery | red |
| steady_test.go:122-457; cmd/api/steady_test.go:13; cmd/worker/steady_test.go:34 | 7, 8, 19 | A jump moves the clock by 1 s at most; after a day away it catches up; rights of both roles | red |
| s/clock_start_test.go:55, 136, 157; s/clock_stop_test.go:12; unnoticed_test.go:155, 185; cmd/api/clock_start_test.go:18; cmd/worker/clock_start_test.go:11 | 8 | Nothing is sent before the clock has started; it goes on until what is held is finished | red; unnoticed planted |
| jump_test.go:64-354 | 9, 10 | Lease, waits, the hour, places and the attempt of the LLM last through 2 min, 1 h, -1 h | red |
| unnoticed_test.go:15, 55 | 9 | **Read closely:** a message taken while another take is running is not taken a second time | planted |
| s/clock_wait_test.go:14, 58; unnoticed_test.go:115 | 11, 12 | `Retry-After` an hour at most; a stop while the channel waits ends what cannot have arrived | red; unnoticed planted |
| p/replayed_test.go:46, 109, 120; s/late_test.go:260, 326; s/places_test.go:343 | 13, 15 | Only a repeat is marked; the mark, or a cancel that finds a record, frees one late place | red |
| s/late_test.go:137, 204 | 14 | 1, 3, 10 cut and passed on together, and after a jump of 5 min: at most 100 in a second, none refused | red |
| s/late_test.go:363, 396, 454 | 16, 26 | Every request cut: one a minute. Kept for minutes, and while two campaigns are stopped: at most 100 in a second | red |
| s/late_test.go:538 | 17 | 1% cut: 80 a second or more | red |
| late_test.go:98-354, 234 | 16, 26 | Which requests count and for how long: open, decided, cancelled or uncertain for 40 minutes; which place is given last | red |
| late_test.go:399-608; unnoticed_test.go:98 | 15, 27 | What `Arrived` may free, beside other writers and after its lease | red; unnoticed planted |
| slot_test.go, block_test.go, place_test.go | 14 | Slots 12.06 ms apart, further with late places | red, change 29 |
| p/clock_test.go:79, 153, 172, 190 | 18 | Clock set either way: shut for a second, never more than 100 | red |
| internal/chaos/chaos_test.go | 20 | Jumps, late requests and cancels under every error: the six rules hold | planted |
| uncertain_test.go:96, 121, 179; internal/httpapi/uncertain_test.go:54; web/src/views/CampaignUncertain.test.ts:96, 119, 131 | 21, 25 | "Belirsiz" until a definite answer on page, API and metrics; what the question before a stop counts | red |

## Left open, accepted by the user (2026-12-30)

| Case | Tried |
|---|---|
| A request later than 60 s whose message is already decided still arrives as a request, so more than 100 requests can come in a second; nobody gets a message from them. Since the last fix only of messages that were sent or refused | In 10: 107 requests, 97 messages; see `## Test report` for the larger number |
| A wait of a channel can end up to 1 s early after a jump | 8 s became 7.5 s |
| Mock providers on different machines have no clock in common (compose starts one) | 09 |
| A clock that jumps while all processes are away looks like time that passed | A day away: caught up after 2.5 s |
| The network keeps every request of a channel for more than about 40 minutes and passes them all on together: more than 100 requests in a second | 45 minutes: 105 kept, 106 in a second, 6 refused by the provider; nobody gets a message twice |

## Comments

- **User decided (2026-12-29):** solved before the delivery. The AI had proposed to leave them as limitations. The clock jumps are one topic and are not brought to the user one by one.
- **User decided (2026-12-30):** one shared clock for the waits (design 2): "makes sense, and it is the right way". `Retry-After` at most 1 hour at once (design 3). Both proposed by the AI. Design 1 (cancelling instead of asking) is not approved: the user wants the first two paths, a late request without and with a clock jump, explained in detail first.
- **User decided (2026-12-30):** design 1 approved in a changed form, as two cases with "belirsiz" until a definite answer; recorded in `DECISIONS.md`, "Permission outranks retrying". It adds design 1a and rows 21-23, none of them tried yet.
- **User decided (2026-12-30):** after the hour a message is cancelled too: "gönderilemedi" if the provider confirms it, "belirsiz" for good without an answer after 70 minutes (proposed by the AI). The four cases under "Left open" stay as limitations. The test changes are to be shown in a table first.
- 2026-12-30: the user saw the 15 test changes and the new sentence of the page, objected to none, and wants the tests that were not run against the prototype taken up in the next session too. The starting prompt of that session, sent by the user, names the approval.
- 2026-12-30: the main session passed 250,000 tokens of context before the code (278,000), so the code starts in a new session.
- **User approved (2026-12-30):** design 1-5 and 1a, test changes 1-15, and the new text under "Belirsiz": "Mesaj sağlayıcıya ulaşmış olabilir ama kesin yanıt alınamadı. Kampanya sürerken sonucu netleştirmeye devam ederiz; kişi aynı mesajı iki kez almaz."
- 2026-12-30, found while running the left out tests: this file said that no test holds the text under "Belirsiz"; `CampaignWatch.test.ts:180` does. `apply_stop()` of migration 009 makes messages due by the clock of the database and has to use `steady_now()` (migration 015). If the database is silent while the processes live on, the steady clock stays behind by that time (17 s in the trial), so waits get longer by it, as the matrix says.
- **User decided (2026-12-30):** finding change 21 by reading is not enough: it is tried first and changed to fit the result. The sentence of the question before a stop ("en çok bu kadarı iptal edilir") is not approved; the user wants to discuss it in the next session.
- **User approved (2026-12-30):** test changes 16-20. The question before a stop: what N counts, the number of open messages in the API, and the sentence, as the AI proposed them after the discussion. The earlier proposal of the AI, "Bekleyen ya da sonucu belirsiz N mesaj", would have counted the messages that are uncertain for good too, which nothing can cancel any more.
- 2026-12-30, decided while writing the tests of the provider and the clock: a message with a cancelled key gets 410 with `{"state":"cancelled"}`, by which the worker knows the provider's own 410; messages of another boot that are dated ahead do not shut a channel; the worker keeps the clock until it has finished what it holds, also after the signal to stop.
- **Hole (2, too fast), closed on 2026-12-30** (red: 10 to 20 requests left before the gap was added; `TestNothingIsSentBeforeTheSteadyClockHasStarted`): after all processes were away the clock is behind for the first 1.5 s. A lease, a late place or a wait written in that time would end at once when the gap is added. Found by the author of the clock by reading. Sending and the attempts of the LLM have to wait until the clock has started.
- 2026-12-30, **hole (2, too fast) in design 4, closed before the code:** found by the author of the tests. Request A gets an answer that cannot be read, retry B is cut, retry C is answered "replayed" because of A; the place of B was to be freed though B may still arrive. Now a place is freed only if every earlier request of unknown fate has one (`TestArrivedFreesNothingWhileAnotherRequestMayBeTheOneThatArrived`).
- 2026-12-30, seen while writing: a cancel that found no connection counts as one that may have left. If the permission comes back after it, the message is "skipped" and not sent: a lost message, never a double or forbidden one. By reading, not tried.
- 2026-12-30: the main session passed 300,000 tokens of context (352,000) and hands over after rows 14-17.
- 2026-12-30, **hole (2, too fast), found by the main session by trying path (a) of the state:** every request is cut and kept by the network, `/readyz` answers, the messages stay open. A place is given again after 60 s and forgets its first request, so every minute 60 more may be on their way: 60 kept after 59 s, 120 after 75 s, 180 after 135 s. Passed on together: **180 requests in a second**, 80 of them refused by the provider. Path 17 and row 16 ("sending goes on") wanted it so, without this number. Prototype: such a place is given again only while no request waits and none is late for less than 60 s. 62 kept after 135 s, at most 88 in a second, 0 refused; the price is that a channel which was stuck goes on up to 60 s later (643 sent 65 s after the network was back). Needs test changes 22-24.
- 2026-12-30, path (b) of the state is **no hole**, tried: `Free` of a paused worker after another made its place late takes the message off the place, which counts for its 60 s and then no more. `Free` is only called for a request that was answered or never left, so nothing of it is on its way.
- 2026-12-30, **hole (2, too fast), small, found by trying what a worker does with `Arrived` after its lease:** request 1 is cut and late, the worker of request 2 stands still until its lease is over, request 3 of another worker arrives first, so request 2 is answered "replayed". That frees the place of request 1, which may still be on its way: one late request too few is counted. The state expected the opposite. Not shown to exceed 100. Fix: `Arrived` frees nothing unless its attempt is the current one. Needs test change 25.
- **User decided (2026-12-30):** the fix of hole 1 as the AI proposed it, and test changes 22-25; the README is updated for it. Hole 2: its test is written first, and the fix, with change 25, enters only if the test proves the hole.
- 2026-12-30, **hole 2 is proved, so its fix enters:** the test in `internal/db` is red ("the place of the cut request 1 is free, want late"), and the real worker gets there: stopped with SIGSTOP while its answer was on the way and continued after its lease (ended in the database), it freed the place of request 1 in 6 of 40 tries.
- 2026-12-30, chaos test: 7 seeds pass, at most 89 requests in a second. The main session found that its rule "no lease of a living worker ends" was blind for a jump back: with `steady_now()` replaced by the clock of the database, seed 8 (-1 h, +2 min) passed. The rule now compares by the clock that does not jump, and notices it (62 attempts). An `Arrived` that does nothing and a cut place that is freed instead of late are noticed only by the count of the test, not by a rule.
- 2026-12-30, **hole 1 is not closed by the approved rule** (`TestRequestsKeptForMinutesStayWithinTheLimitWhenTheyArrive`; the 88 of the prototype was measured without sending going on beside the late ones). Every request cut and kept, minutes made to pass by moving `late_until`, then all passed on while sending goes on; requests in the worst second, and how many of them the provider refused:

| Minutes | Kept | As it was | Approved rule | And requests of open messages keep counting (column `forgotten`) | And those of decided ones until their last lease ends |
|---|---|---|---|---|---|
| 5 | 140, 65 with the rule | 153 (53) | 102 (2) | 102 (2) | **98 (0)** |
| 25 | 85 | - | - | 102 (2) | **90 (0)** |
| 45 | 105 | - | - | 110 (10) | 106 (6) |

  The last rule without the column: 101 (1) after 5 and after 25 minutes, so the column is needed. After 45 minutes more than 100 are kept: no pace of ours closes that, only sending nothing any more. The price of the last rule: 10 s after the network was back 48 a second (5 minutes) and 17 (25 minutes), for about a minute.
- 2026-12-30, mutation list before the last change of the slots, `internal/db` and `internal/sending`: 315 of 323 faults caught. One entry stood under the wrong package; the other 7 got pinning tests, each red 3 times of 3 with its fault. In the first try `TestASilentHolderDoesNotKeepTheRow` failed once under load ("the taker sent nothing to the database"), alone it passed 8 of 8; the reason is not known.
- 2026-12-30, faults planted by the main session: the api listens without waiting for the clock: caught (`TestLoginOfTheProcessThatListensOnlyOnceTheClockHasStarted`). The worker may change every column of `send_places`: caught (`TestTheWorkerCanSendAndNothingElse`). `Arrived` after the result instead of before it: **no test fails**. By reading it cannot free a place too early: if another worker takes the message in between, the attempt is not the current one and nothing is freed, so a place only stays late for longer.
- **User approved (2026-12-30):** the stricter rule for hole 1 (a request goes on counting when its place is given again, and after its message is decided until its last lease ends) with test changes 26-28. **User accepted** as an open limitation, to be written into the README with its measurement: a network that keeps everything for more than about 40 minutes and passes it on together. The user reads the test of a message that is taken a second time (`internal/db/unnoticed_test.go`) closely.
- 2026-12-30, **hole 1 closed up to about 40 minutes** with the final code: 5 minutes 97, 99 and 98 requests in a second (3 runs), 25 minutes 90, none refused; 45 minutes 106 and 6 refused, the accepted limit. All of `internal/sending` and `internal/db` pass. A first run gave 102 because the test let the minutes pass before the second it measures was over; the main session corrected that.
- 2026-12-30, seen by the author of the code, UNTRIED: requests that are kept while the cancels get through belong to decided messages and stop counting after about a minute: the case accepted under "Left open", first row.
- 2026-12-30, at 313 minutes the ticket passed 130% of its estimate. Proposed to the user: a blind check of the new critical parts only, no further tuning of the slots without the user, no test for the order of `Arrived` and the result.
- 2026-12-30, with the final code (`1ca8119`): `make test` passes; the chaos test passes with seeds 1, 6, 8, 24, 2027, 31337, at most 89 requests in a second.
- 2026-12-30, **hole (2, too fast), worse than reported: requests that are kept while the cancels get through.** The author of the code had taken it for the accepted case (107 requests). Tried by the main session: the network cuts and keeps every message, `/readyz` and the cancels get through, and campaigns are stopped one after another. A cancelled message stops counting when its last lease ends, though its request may still arrive, so each stop makes room for 60 more. Passed on together, requests in the worst second:

| Campaigns stopped | Kept | Now | Prototype |
|---|---|---|---|
| 1 | 120, prototype 63 | 132 | 87 |
| 2 | 180, prototype 66 | 193; 193 without speeding up the time (3 minutes) | 87 |
| 5 | 360, prototype 75 | 373 | 88 |

  Nobody gets a cancelled message (0 delivered in all runs), but messages that were still to be delivered were refused as well. By reading, a withdrawn permission and the end of the hour get there the same way; only the stop was tried. Prototype: a request whose message was cancelled at the provider counts for 40 minutes, and its place is given again like one of an open message.
- 2026-12-30, **hole (2, too fast), small: the bound has no margin.** 60 requests kept, nothing stopped, passed on while sending goes on, 8 runs: 99 to 101 in a second, in 2 of the 8 the provider refused one (one of the 8 with the prototype above, which does not matter here). Prototype `slotShare = 100 - places - 5` instead of `- 1`: 93 to 96 in 6 runs, none refused; the usual speed is 83 instead of 87 a second, 81 with 1% cut.
- 2026-12-30, a crash of the database server that loses the last places, tried: a server process killed with SIGKILL while 10 requests waited in a network that stood still, 26 crashes at 0 to 1.5 s after the tenth, 6 of them with the WAL writer at 10 s. No place was lost: just before the crash 168 bytes were not on the disk, because the commits of the clock and the takes write out what came before. If all 10 are taken away by hand: 20 on their way, 102 to 103 in a second, 2 to 3 refused (12 runs). The margin above does not change that.
- **User decided (2026-12-30):** both fixes as the AI proposed them (a request of a message that was cancelled at the provider counts for 40 minutes; `slotShare` with a margin of 5), with test change 29: the intervals in the tests of `internal/db`, 11.5 ms becomes 12.06, 12.97 becomes 13.67 with 10 late places, 26.28 becomes 29.29 with 50. The crash of the database server is written into the README as an open limit. No more rounds of writing tests unless something is critical, because the limit of use is reached: so the blind check, which the AI had proposed to narrow, is left out. The ticket is to be closed, with a summary of the rate limit on one page in `DECISIONS.md`.
- 2026-12-30, while closing the two holes: the author of the code saw that a message uncertain for good stops counting with its lease too. The same hole by another door; closed with the same rule and a case in the same test.
- **User accepted (2026-12-30)** as an open limit in the README: the network keeps the first request of messages whose repeat gets through, 258 requests in a second (accepted before with 107). The merge without asking again was allowed if the runs are clean; the list found one fault that no test noticed, so the user is asked.
- 2026-12-30: the pinning test for that fault was written by the main session (three lines added to a test), not by a subagent.

## Handoff

- **Next:** the rest of 20 on `ticket/20`, which has `main` with this ticket in it; then the two rules for Haiku; then the last copy of `ai-sessions/`. Target Friday 2027-01-01 15:00, delivery 17:00.
- The limit of use is reset on Thursday 2026-12-31 in the evening; until then only what the user asks for. No paid run without the user.
- `make test` ran at `e27b832`; after it one test got three lines (`c8e1baf`). The first `make test` of 20 covers it.
- `make test-mutation` for the whole list takes about 56 minutes; four faults of `internal/sending` ran out of time in it because no test was known for them. `caught.tsv` names their tests now.
- 20 compares the documents with the code once more: numbers of speed (83 a second, slots of 12.06 ms) are new, those measured before the margin are marked so or older.
- `eval/results/mock-unseen.*` lies uncommitted in the working tree, from before this ticket; not looked at.
