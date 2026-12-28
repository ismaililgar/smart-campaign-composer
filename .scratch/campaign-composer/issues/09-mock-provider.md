# 09: Mock provider

**What to build:** A separate service that imitates the SMS and email service, deduplicates and produces realistic errors comes with `docker compose up`.

**Blocked by:** 01 (Skeleton), 21 (Database role, seed switch and audit)

**Status:** in review: holes left to fix, see `## Handoff`; not merged

**Estimate:** 1 h, 25 min of them the user. **Actual:** about 1 h 40 min up to the handoff, waiting for the user and the change of the process included; more than 30% over

- [ ] The idempotency key is required; check and record are one atomic step. Even if the same key arrives concurrently, a single message is delivered and the first result is returned
- [ ] The same key with different content is rejected
- [ ] The key records are in their own separate database and are not lost on restart
- [ ] The state can be queried by key
- [ ] The limit of 100/s per channel is applied, with 429 above it; every request received is recorded with its time
- [ ] `Retry-After` comes both in seconds and as an HTTP date
- [ ] The rates of temporary error, permanent error, delay, random 429 and "accepted but the connection dropped" are set with environment variables; the defaults are the same as in `DECISIONS.md`
- [ ] Tests can choose the error they want, without randomness

## Paths

From the look from outside (2026-12-28, Sonnet 5.6, 48,000 tokens, 13 s), in its order, and one found while trying the draft (13). "Row" is a row of the test scope, P1-P6 the questions below.

| # | Path, and what the person who gets the message could experience | Closed by |
|---|---|---|
| 1 | A retry under another key: the message more than once | Ticket 10, criterion "Every attempt for the same message carries the same idempotency key and the same content"; the row of `messages` is unique (05) |
| 2 | The provider or its database restarts and forgets the keys: the message more than once | Row 4 |
| 3 | The same key at the same moment, or the provider cut off between check and record: more than once, or never although it looks sent | Rows 2, 5: check, decision and record are one statement; the record is the delivery |
| 4 | The state is asked while the first request is still inside: the marketer sees "skipped" or "failed", the person gets the message | Rows 7, 14: decided and stored before any delay, within 5 s or not at all, while the worker waits 10 s. Ticket 12: asks only once the attempt is over (criterion added) |
| 5 | A limit per fixed second, or forgotten at a restart: more than 100 in a second | Rows 8, 10 |
| 6 | Permission withdrawn or campaign stopped between two attempts: a message that is no longer permitted | Ticket 10, "Permission and campaign state are read right before every attempt", and 12. A request already handed over cannot be recalled (`DECISIONS.md`) |
| 7 | The same key with another person or text, also after the database of the app was reset: the intended person gets nothing and it looks sent | Row 3 (refused, never "accepted"); P1: both databases are in one volume and are deleted together |
| 8 | An error or 429 stored for the key: the person never gets the message; or an "error" after the delivery | Rows 6, 11, 12 |
| 9 | Records that miss requests: the tests of 10, 12 and 16 pass while people get too much | Row 9 |
| 10 | Accepted, answer later than the timeout of the worker: the marketer sees "failed" | Rows 7, 13, 14; ticket 12, criterion "queried before it is closed" |
| 11 | Refused requests fill the limit, or `Retry-After` is too short: the channel stays shut and people get nothing | Rows 8, 11. All workers coming back together: ticket 10, slots |
| 12 | Test errors or a reset reach a running campaign | Row 17: no endpoint resets anything or chooses an error; tests have databases of their own |
| 13 | The key in the header `Idempotency-Key`: Go's HTTP client repeats a dropped request by itself. More than 100 in a second is possible, and an attempt that no permission check preceded | P2: the key is in the body. Row 15 |

## Test scope

**Status:** approved by the user (2026-12-28), with every answer under "Questions".

**Interface** (10 and 12 build on it), JSON:

- `POST /messages` `{key, channel, address, subject, body}`: 200 `{state: "accepted", id, at}`; 422 `{state: "refused", reason}` for good; 400 unusable request; 409 the key has another content; 429 with `Retry-After`; 503 temporary.
- `GET /messages/{key}`: 200 with the state `accepted` or `refused`; 404 no record. `GET /healthz`, `GET /readyz`.
- A request is recorded first, then checked against the limit, then given an outcome, then stored, then answered.

**Tried on 2026-12-28** in throwaway containers with PostgreSQL 17.12: 200 requests with one key at once, half with another text: 1 new, 99 the same, 100 refused. Limit counting refused requests too: at 130/s, 100 pass in 4 s and then none; counting only what passed: 400 of 520, at most 100 in any second. Times forgotten at a restart: 200 in one second; read back: 100. Limit kept in the database, two processes: at 99, 130 and 300/s on both channels at once at most 100 passed in any second; judging a request took 2 ms (median), and one channel can judge about 3,500 a second. An HTTP date cut to whole seconds is shorter than the wait asked for in 999 of 1,000 cases, so it is rounded up. A second database with a role of its own: by default each role can connect to the other database; after `REVOKE CONNECT ... FROM PUBLIC` the app is. One `POST` with the header `Idempotency-Key` and a dropped connection: two requests at the provider, no error at the client; with the key elsewhere one request and an error.

| # | Case | Expected | Basis |
|---|---|---|---|
| **B1. A key is delivered once** | | | |
| 1 | A message on each channel; key, channel, address, body missing, empty or of the wrong kind; an unknown channel or field; a subject for an SMS, none for an email; not JSON; too large | Accepted and stored as sent; 400, nothing stored | K1 |
| 2 | The same request again, and 200 at the same time | One record; every answer has the first id and time | K1, path 3 |
| 3 | The same key with another channel, address, subject or body, one at a time; after an acceptance and after a refusal; at the same time | 409; the first record unchanged | K2, path 7 |
| 4 | Provider stopped, killed and started again; PostgreSQL restarted | The same key gives the first answer | K3, path 2 |
| 5 | Connection to the database cut at each statement; database silent | Stored wholly or not; the same key afterwards gives one record; answered within 5 s | K1, path 3 |
| 6 | State of a key: accepted, permanently refused, unknown, after a temporary error, after a 429 | `accepted`, `refused` with its reason; 404 for the last three | K4, path 8 |
| 7 | State asked while the answer is delayed | Already `accepted` | K4, path 4 |
| **B2. The limit** | | | |
| 8 | 100 and 101 in a second, across the edge of a second, 130/s for 3 s, both channels at once, repeated keys | At most 100 pass in any second, per channel; afterwards messages pass again; repeats count | K5, paths 5, 11 |
| 9 | Every kind of request, 400, 409, 429 and dropped ones too, 200 at the same time | Each recorded once, with the time it was judged by, channel, key and outcome | K5, path 9 |
| 10 | Restart in the middle of a full second; two provider processes on one database | Still at most 100 in all | K5, path 5 |
| 11 | `Retry-After` of consecutive 429s of a channel | Seconds, HTTP date, seconds; never earlier than the channel is free; key not stored | K6, path 11 |
| **B3. Errors** | | | |
| 12 | Each error chosen by a test: temporary; permanent; random 429; for a new key and for one already accepted | 503 and nothing stored, the next try can be accepted; 422 again at every repeat; 429; what was accepted stays accepted | K7, K8, path 8 |
| 13 | Accepted but dropped | Stored, no answer; the same key gives the first result | K7, path 10 |
| 14 | Delayed; the client gives up meanwhile | Stored before the delay; no lock or transaction is held; other requests are answered | K7, paths 4, 10 |
| 15 | Go's HTTP client, reused connection, dropped answer | One request recorded, the client sees an error | Path 13 |
| 16 | Rates: defaults of `DECISIONS.md`; each at 0 and 100; negative, over 100, sum over 100, no number | 10,000 draws with a fixed seed near the rates; always or never; the provider does not start and names the variable | K7 |
| **B4. It runs in compose** | | | |
| 17 | Through `main.go`: empty server, server that already has the campaign data, second start, two starts at once | Comes up, keys kept; no endpoint but those above | K3, path 12 |
| 18 | Rights: the app in the database of the provider, the provider's role in that of the app | Cannot connect; can read no table | K3, P1 |

- **K1-K8:** the criteria above, in their order.
- **Mutation list:** faults in the deduplication, the comparison of the content, the limit and the errors.
- **By hand:** `docker compose up --build` on an existing volume, a message with `docker compose exec`.

**Gaps**

- The provider decides within 5 s and the worker waits 10 s; a request held up longer in the network itself could still arrive after a state query. Nothing in 09 can tell; 12 decides how long it waits before it asks.
- It does not check phone numbers, email addresses or text lengths; the database of the app does.
- If its database is down, a request cannot be recorded; it gets 503 and is not accepted.
- PostgreSQL is shared: when it stops, app and provider stop together.

**Questions, with the approved answers**

| # | Question | Answer |
|---|---|---|
| P1 | Where are the keys kept? | A second database on the same server, with a role of its own, made by the provider at its start |
| P2 | Where does the key travel? | In the body, not in the header `Idempotency-Key` |
| P3 | What counts for the limit, and where is it kept? | What passed, in any window of 1 s; every request is recorded. In the database, under a lock per channel, so that a restart or a second process does not start a limit of its own |
| P4 | Which results are kept for a key? | Accepted and permanently refused; temporary errors and 429 are not |
| P5 | How does a test choose an error? | In Go, when it builds the provider; with the running process by a rate of 100. No header, no endpoint |
| P6 | How long is a delay? | 2 s, set by a variable; 12 and 16 also try more than the 10 s of the worker |

## Comments

- **2026-12-28, three points asked about before the approval:** The user wanted the key in the body, the limit that starts again (edge of a second, restart) and the limit of several provider processes explained in detail. The AI had listed the last one as not supported, with the times of the requests in the memory of the process. While answering, it tried the limit in the database instead, which closes both the restart and a second process, and changed its own proposal (P3, row 10). The user approved the scope with this change and the other five answers.
- **2026-12-28, agent review.** The main session read the whole diff, ran each `test:` commit in a copy of its own (all fail on assertions), planted 17 faults beyond the mutation list and tried compose in a project of its own: started beside existing campaign data, PostgreSQL and provider restarted, the same key gave the same id and time, another text 409.
  - 16 of the 17 faults were caught. The one that was not: the work ends when the client leaves, so a request may stay unrecorded. The code was right; a test was added (66c1a27), with two more for a start after a crash between role and database and for a stop during a long delay.
  - The limit tests were repeated four times under load and never failed.
- **Blind check** (Sonnet 5.6, 78,000 tokens, 3.5 min; 21 tests): two bugs, both reproduced and fixed test first. Two keys that differ only in unreadable characters were one message, and the second sender was told "accepted" (c4057a6, fabb4ee). Rates of exactly 100 in all could be refused through rounding (fdd3603, 7a60294). None of its tests entered the repository; the cases are in ours.
- **Rows 2 and 8 meet:** 200 requests with one key at once cannot all pass a limit of 100. The tests of rows 2 and 3 send again after a 429, as a worker would, and expect the first id.
- **Decided while building:** 400 and state queries are recorded but do not count for the limit; repeats, 409, temporary errors and random 429 do. `Retry-After` is always 1 s, the longest a full channel needs. A 422 carries the reason `address_rejected`.
- **Cost:** look from outside 48,000 tokens, tests and code 215,000, blind check 78,000.
- **Trailers:** the commits of the subagent name Opus 5.6 as co-author, as the main session told it to; Sonnet 5.6 wrote them.
- **2026-12-28, presentation.** The user approved the two proposals (a channel stays shut after a clock set back; 400 and state queries do not count), asked for two rows of "Not covered" in detail, and wanted the action for clocks that differ noted with its limitation (criterion in 12, `DECISIONS.md`, README). The AI had offered both rows as known gaps without having tried them. Tried afterwards in copies:
  - Client: with the key in the header, 2 requests are recorded for one send; without it, 1. So the count can tell the two apart.
  - Slow database: with `messages` locked for 2 s, 117 messages were stored in one second although at most 100 passed the limit in any second. With the judging and the storing in one transaction it is 100, and all existing tests pass. Awaits the user.
- **2026-12-28, the user approved** the fix of the hole of 117 messages (085a2d9, 029f75a) and the control test of the client (42e5240). Both are built by the subagent and **not yet reviewed by the main session**.

## Test report

As the subagent left it at 2a1e32b, not checked by the main session. Files without a folder are in `internal/provider`.

**Not covered**

| Case | What the marketer / the person would experience | Why no test |
|---|---|---|
| TRIED, open: the database clock is set forward 2 s while a channel is full | 200 messages of one channel stored within 0.1 s, with 1 and with 2 providers | No test in the repository. A 10 ms hold under the channel lock closed it in a copy, at about 80/s and with 6 existing tests failing |
| TRIED, open: the database clock is set back while a channel is full | Every request of that channel is refused until the clock catches up, Retry-After says 1 s: nobody gets a message on it meanwhile | Left unchanged on the reviewer's instruction |
| TRIED, open: the commit of one message takes 2 s after its time was read | 101 messages of a channel become visible in one second (by messages.at: 100) | OFFSET 98 (99 per second by judged time) gave 100 in a copy; it changes existing expectations |
| TRIED, open (also before today's fix): the network to the database goes silent while the write waits for a lock | The sender gets 503, the state query says no record, and the message is stored later, when the lock is gone: the person may get a message the app believes was not sent | statement_timeout 4 s on the provider's connections stopped it in a copy; not in the code |
| TRIED: a request answered 503 because a write was held over 5 s | It is not in `requests` (judgement and message are one transaction): the record of every request has a gap there | Consequence of closing the hole |
| Exactly 1,000,000 us after the 100th request | It passes, so a closed window holds 101 | A red test is possible (a clock function found first by search_path, tried in a copy) and `<` turns it green with every test passing; not committed |
| The provider and the sender on clocks that differ, Retry-After as a date | The sender comes back too early or too late | One host in compose; the date is from the database clock |
| A subject of only spaces, an address that is no phone number or email, text over the limits of the app | Accepted | Recorded gap: the database of the app checks these |

**Closed by hand or by another ticket**
| Case | Where and how |
|---|---|
| Restart of PostgreSQL itself (row 4) | By hand: `docker compose restart postgres mock-provider` on project cc-t09-hand: same id and time afterwards. Tests only end every connection and check the tables are logged |
| `docker compose up` on an existing volume, health check, no published port, api not depending on it | By hand (same run); no automated test reads compose.yaml or the Dockerfile |
| `main()` itself (port 8080, signals) | By hand (same run); tests call `run` |
| A 503 does not prove that nothing was stored (lost database answer) | Ticket 10 treats 503 as unknown; 12 queries before closing |
| Worker uses one key and content per message; permission read before each attempt | Tickets 10, 12 |

**Covered**
| File:line | Row | Case and expected result | Known by |
|---|---|---|---|
| deliver_test.go:15 | 1 | SMS and email with odd text: accepted, stored as sent | red |
| deliver_test.go:47 | 1 | 40 unusable requests (each field missing, empty, null, number, list; unknown field/channel; subject rules; not JSON; too large; long key; zero byte): 400, nothing stored | red (all against the 501 stub); no planted fault for single rules |
| deliver_test.go:129 | 2 | Same request again and 200 at once: one record, same id and time (429s are sent again) | red; mutation |
| deliver_test.go:153 | 3 | Other channel, address, subject, body, or the same characters split differently; 100 at once with two bodies: 409, first record unchanged | red; mutation |
| errors_test.go:77 | 3,6,12 | Permanent refusal: 422 at every repeat, state refused with reason, other content 409; an accepted key is not refused | red; mutation |
| deliver_test.go:205 | 4 | New handler and pool after all connections ended: same answer; tables logged | red; mutation (unlogged) |
| process_test.go:257 | 4 | Process killed (SIGKILL) and started: same answer | red (on the 501 stub) |
| lost_test.go:143 | 5 | Connection cut or silent at each write, before and after it arrives: one record, 200 or 503 within 5.5 s | red; planted (8 s) |
| limit_test.go:248 | 5,10 | Silent at each write: another provider uses the channel at once | pinning; planted (explicit transaction) |
| deliver_test.go:233 | 6 | Accepted: found; unknown, near-miss and injection text: 404 | red |
| errors_test.go:38 | 6,12 | Temporary and random 429: nothing stored, next try accepted; on an accepted key it stays accepted | red; mutation |
| errors_test.go:149 | 7,14 | Delayed: already accepted in the state query, client gives up, no transaction or connection held, others answered | red; planted (connection held) |
| limit_test.go:71 | 8 | 101 at once on both channels: 100 each; a second later passes | red; mutation |
| limit_test.go:95 | 8 | 100 before the edge of a second, 20 after: refused | red; mutation |
| limit_test.go:110 | 8 | 130/s for 3 s: never over 100 in a second, at least 250 pass | red |
| limit_test.go:141 | 8 | 100 repeats of one key fill the limit | red |
| limit_test.go:181, errors_test.go:238 | 9 | Every kind of request recorded once with channel, key, outcome, counted or not | red; mutation |
| turn_test.go:15 | 8,9 | A request waiting for the lock is judged by the time of its turn | pinning; planted |
| limit_test.go:230 | 10 | Two providers and a new one: 100 in all | red; mutation |
| limit_test.go:276 | 11 | Retry-After seconds, date, seconds per channel; not too short; key not stored | red; mutation |
| turn_test.go:56 | 11 | Date rounded up when the channel is free between two seconds | pinning; planted |
| errors_test.go:115 | 13 | Dropped: no answer, stored, same key gives the first result later | red; mutation |
| errors_test.go:195 | 15 | Go's client on a reused connection sees the error and does not repeat | red; planted (key header: fails at the "reused" check, so the count of 1 itself never failed) |
| errors_test.go:269 | 16 | Defaults; 10,000 draws within 3 sigma | red; mutation |
| errors_test.go:299 | 16 | Each rate at 100 always, all at 0 never | red; "all at 0" planted |
| errors_test.go:337 | 16 | Negative, over 100, NaN, no number, sum over 100, bad delay: error starts with the variable | red; mutation |
| process_test.go:270 | 16 | Rate 100 and delay through `run` | red |
| process_test.go:293 | 16,17 | Missing or broken URL, role of owner or app, database of the app, bad rate: no start, variable named, no password | red; planted (URL in error) |
| process_test.go:193 | 17 | Empty server, health, 10 other endpoints 404/405, second start keeps keys | red |
| process_test.go:221 | 17 | Server with campaign data | red |
| process_test.go:239 | 17 | Two starts at once | red; planted (no lock) |
| health_test.go:11 | 17 | readyz follows the database, healthz does not; state query 503 | red; mutation |
| process_test.go:348 | 18 | App cannot connect to the provider's database; provider reads no table of the app | red; planted (REVOKE removed; GRANT to PUBLIC) |
| text_test.go | 1 | Bytes that are no UTF-8, half a surrogate pair, U+FFFD in key, address, subject, body: 400, nothing stored, recorded invalid; a whole pair accepted | red (c4057a6); mutation |
| sum_test.go | 16 | Rates of exactly 100 in all accepted, 100.1 refused | red (fdd3603); mutation |
| gone_test.go | 9, 14 | Sender leaves while waiting for the lock: request recorded, message stored | pinning; planted and mutation |
| cmd/mock-provider/stop_test.go | 17 | Role without database: next start comes up | pinning; planted |
| cmd/mock-provider/stop_test.go | 14, 17 | Stop during a 30 s delay: ends without error in under 10 s, same key gives the first result | pinning; planted (deadline as error; stop that waits) |
| held_test.go | 8,14 | Messages table locked 2 s under 250 requests: at most 100 of a channel visible or stamped in a second, message time = judged time, email unaffected, messages pass afterwards | red (085a2d9: 200 in one second); mutation (message time) |
| held_test.go | 5,14 | Write held over 5 s: 503, nothing stored | pinning; NOT TRIED with a planted fault |
| repeat_test.go | 15 | Reused connection: with the header Idempotency-Key 2 recorded requests, without it 1 | pinning; planted (header renamed: 1, want 2) |

## Handoff

- **State:** in review at 2a1e32b, not merged, not approved. Reviewed up to a74210f; `make test` passed there. **Not reviewed:** a74210f..2a1e32b (one transaction, `held_test.go`, `repeat_test.go`, mutation list), and no full `make test` since.
- **Holes that experiments of the subagent showed, to be fixed test first before the presentation** (rule "a label needs an experiment"); repeat each trial yourself:
  1. No permission, untrue: the network goes silent while a write waits for a lock; the sender gets 503, the state query says "no record", and the message is stored afterwards. A `statement_timeout` of 4 s on the provider's connections stopped it in a copy.
  2. Too fast: a clock set forward by 2 s passed 200 messages in 0.1 s, also with two providers. The one remedy tried (holding the lock for 10 ms) breaks 6 tests and allows about 80/s. Look for another, or take it to the user as a hole with its number.
  3. Too fast: exactly 1 s after the 100th request one more passes, 101 in a closed second. `<` for `<=` closes it, with a red test.
  4. Too fast: when a commit takes 2 s, 101 messages become visible in one second.
- **To hole 1:** the trial was a write that waited 8 s; the state query in between said 404. The code before 029f75a does the same. **To hole 3:** the red test gives the database a `clock_timestamp` of its own, found first by `search_path`. **To hole 4:** 99 instead of 100 by judged time gave 100 visible, but changes existing expectations, which only the user can approve.
- **Price of the one transaction:** a request that gets 503 because its write was held over 5 s is not in `requests` (0 rows): 10 and 16 cannot count on every request being there.
- **UNTRIED: possible holes:** a commit that stalls and never returns (sender sees 503, the person may or may not get the message); several stalled commits in a row; a shorter hold than 10 ms for hole 2.
- **Mutation:** the subagent reports 38 of 38 for the provider; not run by the main session.
- **Then:** the column "Tried" in the table above, a planted fault for the row "not tried", the section `## Matrix` (rows named by `.githooks/ticket-check 09 main ticket/09`, which must exit 0), README and `DECISIONS.md` where a hole changes them, `make test`, `make test-mutation`, presentation. Say there what was wrong in the first one.
- **Approved already:** 400 and state queries do not count; a channel stays shut after a clock set back; the action for clocks that differ (12).
- **After the merge:** ticket 23, in a session of its own, then 10. `23` has a draft, untried.
- **Limitation of the hook:** it reads committed files of the branch; run it after the document commit.
