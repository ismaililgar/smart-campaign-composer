# 09: Mock provider

**What to build:** A separate service that imitates the SMS and email service, deduplicates and produces realistic errors comes with `docker compose up`.

**Blocked by:** 01 (Skeleton), 21 (Database role, seed switch and audit)

**Status:** in progress on `ticket/09`

**Estimate:** 1 h, 25 min of them the user. **Actual:** -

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
