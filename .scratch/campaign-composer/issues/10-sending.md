# 10: Sending within the rate limit

**What to build:** Two workers send the messages of the approved campaign; even if a worker crashes, every message is completed and reaches the person once. However many workers run, the provider receives no more than 100 requests per second on a channel.

**Blocked by:** 05 (Content and approval), 09 (Mock provider)

**Status:** ready-for-agent

**Estimate:** 3 h, 60 min of them the user. **Actual:** -

- [ ] 2 workers run in compose; they cannot lease the same message at the same time
- [ ] The lease is 60 seconds and the provider timeout 10 seconds; no transaction is open while waiting for the provider's answer
- [ ] Permission and campaign state are read right before every attempt; without permission the message becomes "skipped: no permission" and the provider is not called
- [ ] Every attempt for the same message carries the same idempotency key and the same content
- [ ] The key of a message is never used again for another campaign, also after the numbers of the campaigns start over (tables emptied, an older copy of the database put back) while the provider keeps its keys. Seen on 2026-12-28: after `TRUNCATE campaigns RESTART IDENTITY CASCADE` the next campaign is number 1 again. Question for the scope: what is added to campaign + person + channel
- [ ] Messages of an approved campaign cannot be deleted or emptied, and their text and address cannot be changed, also by the owner of the tables (tried in the review of 05: all of it succeeds today)
- [ ] One attempt is one request at the provider: the HTTP client of the worker repeats nothing by itself, also when the connection drops (path 13 of 09)
- [ ] The message of a worker that crashes before sending or after the provider's answer is completed by the other; the provider records a single delivery
- [ ] The late result of a worker whose lease has expired is not written
- [ ] Every attempt is recorded with its time, result and reason
- [ ] On a shutdown signal the worker takes no new work and finishes what it has
- [ ] When all messages have reached a final state, the campaign is completed
- [ ] Until 12 brings the retry, compose runs the provider without random errors

Rate limit (from 11):

- [ ] Every attempt, retries included, takes a time slot from the channel's single row in the database
- [ ] The SMS and email limits are independent of each other
- [ ] With 1, 2 and 4 workers, no 1-second window in the provider's records exceeds 100
- [ ] A worker that misses its slot takes a new one; accumulated slots do not cause a burst
- [ ] Adding and killing workers during the test does not break the limit
- [ ] The slot interval is chosen by measurement; the value, the measurement and the speed reached are written to `DECISIONS.md`
- [ ] The mutation list is extended with the rules of this ticket and `make test-mutation` passes
- [ ] The tests of the worker, with several workers at once, run under the race detector of `make test` (on since 03); a race planted in the worker makes them fail (user: a message to the wrong people is a very big problem)
- [ ] With several campaigns sent at the same time by several workers, every person gets the text of a campaign they were a recipient of, with their own name and address, and nobody else gets anything

## Prototypes

One round, 2026-12-28, outside the repository: the real provider code, workers as processes of their own, PostgreSQL 17.12, 400 to 1,000 messages per channel, both channels at once. In every run that ended each message was stored once at the provider. "Most" is the most requests that arrived in any second.

| Tried | Came out |
|---|---|
| 1, 2 and 4 workers, a slot every 10.5 ms | Most 96, 97, 97; 95 a second |
| A slot every 10 ms and 10.2 ms, 4 workers | **Over the limit:** the provider judged 102 and 101 in a second and refused 13 and 2. At 10.3 ms its records reached 100. Both short intervals ran beside other load |
| Clock of the database forward by 10 ms to 1 h; to and fro by 5 s, 40 times | Most 98; most 97. A lease ends early, so 1 message was handed over twice with the same key: stored once |
| Clock back by 30 ms to 1 h | Most 96, a pause of about 1 s for each step. Without the rule for a clock set back the run did not end in 130 s |
| 2% of the commits take 1.5 s | Most 96; 24 to 28 a second |
| A worker killed every 0.7 s, six times | Most 97; all 700 sent after the leases ended |
| A worker frozen for 0.6 s, eight times | Most 97, also without the check for a late slot: a worker holds one slot of a channel at a time |
| 3% of the answers after 12 s, longer than the worker waits | 515 and 516 requests for 500 messages, 500 stored |
| The database of the provider stops for 1 s, four times | Most 96 arrived, but the waiting ones are judged together: 60 of 1,060 got a 429 and waited for the end of their lease. Nobody got more than the limit allows |

## Design

**One row, one time.** `messages` gets `attempt` (0) and `next_at` (null). A message may be taken if it is not final and `next_at` is null or past. Taking it sets `state = 'sending'`, `attempt + 1`, `next_at = now + 60 s` and writes the row of the attempt, in one statement with `FOR UPDATE SKIP LOCKED`, at most 10 of a channel at a time. So the lease and, in 12, the time of the next try are the same column. The number of the attempt is the proof of the lease: a result is written only `WHERE attempt = mine AND state = 'sending' AND next_at > now`. A `next_at` further ahead than a lease can be comes from a clock that was set back: due.

**States.** `queued` → `sending` → `sent`, `failed`, `skipped` or `uncertain`. A final state never changes, by a trigger. 12 adds `cancelled`.

**`attempts`** (message, number, leased, sent, ended, outcome, reason) is committed before anything leaves. A row without an outcome says "may have been sent", which is what 12 needs to ask the provider instead of guessing.

**`send_slots`**, one row per channel. A worker locks it, reads the clock of the database after the lock, takes `max(next_at, now)` and adds 10.5 ms. A slot is given at most 25 ms ahead and is missed 25 ms after its time, measured with the monotonic clock of the worker from before the clock was read. In any second at most (1 s + 25 ms + 25 ms) / 10.5 ms = 100 fit, also when the clock jumps forward. A row more than 1 s ahead means a clock set back and is put to now + 1 s. The commit of a slot does not wait for the disk.

**Order for each message**, in the loop of its channel: free place among 10 requests at once → slot → wait → read permission, approval and lease (11 s must be left) in one query → slot still good? otherwise a new slot and a new check → `POST`, 10 s, no transaction open → write the result. Permission is therefore read after every wait.

**Answers.** 200 with `accepted`: `sent`. 400, 409, 422: `failed` with the reason. Everything else (429, 5xx, timeout, dropped, unreadable): not final, noted at the attempt, tried again with the same key when the lease ends. No permission: `skipped`, unless an earlier attempt may have arrived (anything but a 429): then `uncertain`.

**The client** follows no redirect, uses no proxy and has no way to rewind a body, so Go never sends a request again by itself.

**Key:** `<random UUID of the campaign>:<person>:<channel>`. The UUID is made with the campaign.

**Completed** is computed (approved, no message left that is not final), never stored: two workers with the last two messages cannot both miss it, and an approved campaign stays unchangeable.

**Parts.** `internal/sending` (loop, client), `internal/db` (queries), `cmd/worker`. The worker logs in as `campaign_worker`: reads permissions and messages, changes only state, attempt, next_at and reason of a message, attempts and slots. `api` sets its password at the start, as for `campaign_app`.

**Interface**, for the two subagents:

```go
// internal/db
func WorkerConfig(url string) (*pgxpool.Config, error)                       // the user must be campaign_worker
func SetWorkerPassword(ctx context.Context, owner *pgxpool.Pool, password string) error
const LeaseTime = 60 * time.Second; RequestTime = 10 * time.Second
const SlotInterval = 10500 * time.Microsecond; SlotAhead = 25 * time.Millisecond; SlotLate = 25 * time.Millisecond
func NewQueue(pool *pgxpool.Pool) *Queue
type Leased struct { ID int64; Attempt int; Key, Channel, Address, Subject, Body string }
func (q *Queue) Take(ctx context.Context, channel string, limit int) ([]Leased, error)
type Slot struct { Given bool; Wait time.Duration; Read time.Time }          // Read: just before the clock of the database was read
func (q *Queue) Slot(ctx context.Context, channel string) (Slot, error)
type Verdict string                                                          // MaySend, NotPermitted, Unsure, LeaseOver
func (q *Queue) Check(ctx context.Context, m Leased) (Verdict, error)
type Result struct { State MessageState; Outcome, Reason string; SentAgo time.Duration } // State "" = not final; SentAgo 0 = nothing was sent
func (q *Queue) Finish(ctx context.Context, m Leased, r Result) (written bool, err error)
type Progress struct { Queued, Sending, Sent, Failed, Skipped, Uncertain int; Completed bool } // Campaign.Progress *Progress, of an approved one
// internal/sending
type Options struct { Timeout time.Duration }                                // 0 = db.RequestTime
func New(q *db.Queue, providerURL string, o Options) *Sender
func (s *Sender) Run(ctx context.Context)                                    // returns when ctx has ended and what it held is finished
// cmd/worker: run(ctx, getenv) error; DATABASE_URL, PROVIDER_URL
```

`attempts`: message_id, number, leased_at, sent_at, ended_at, outcome, reason. `campaigns.send_key uuid`. `api` reads the optional `WORKER_DATABASE_URL` and gives the role its password. JSON of `GET /api/campaigns/{id}` of an approved campaign: `"progress": {"queued", "sending", "sent", "failed", "skipped", "uncertain", "completed"}`. Outcomes of an attempt: `accepted`, `refused`, `rate_limited`, `no_permission`, `unknown`.

**What 12 adds without changing this:** a wait of 2 s to 5 min in `next_at` (and the bound of the clock rule), `blocked_until` in `send_slots` for a 429, the end 1 h after the first attempt, the question to the provider before `uncertain`, and the stop as one more condition of the check.

## Paths

From the look from outside (2026-12-28, Sonnet 5.6, 50,000 tokens, 13 s), in its order; 13-16 were found while trying.

| # | Path, and what the person or the marketer experiences | Closed by |
|---|---|---|
| 1 | Accepted, answer lost, handed over again: the message twice, or "failed" although it arrived | Rows 10, 14, 15 |
| 2 | Worker dies or loses the database between handing over and recording: twice | Rows 7, 18, 19; the provider keeps its keys (09) |
| 3 | Slots used late or in a bunch; a repeat without a slot: more than 100 in a second | Rows 11-13, 21 |
| 4 | Clocks that jump, restarts, fixed seconds: up to double the limit, or a lease that never ends | Rows 6, 12, 22 |
| 5 | Permission withdrawn while the message waits: a message no longer permitted | Rows 16, 17. What is withdrawn after the last check, about 25 ms and the way to the provider, cannot be caught (`DECISIONS.md`) |
| 6 | The same wish approved as two campaigns: everybody twice | Ticket 05: the second needs a confirmation of its own. A marketer who confirms it sends twice on purpose |
| 7 | Text or list changed between looking and approving; texts filled in later | Ticket 05: version and list are compared, the text is stored with the message. Row 2 keeps it |
| 8 | Address read at sending, or messages mixed up in a worker: a stranger gets it, or another name | Rows 2, 20. The address of the approval counts: if a number changes hands after it, the new holder gets the message. Nothing in the app changes an address |
| 9 | "Completed" too early, or never | Row 23. Never: a message whose errors do not end is tried without end until 12 ends it after 1 h |
| 10 | A long outage uses up the tries: never sent | None are used up in 10; 12 ends after 1 h |
| 11 | A late result overwrites a newer one: sent again, wrong numbers | Rows 8, 9 |
| 12 | A name that holds a variable or markup | A name has only letters (`internal/person` and the database), limits are checked at the approval (05) |
| 13 | The provider stands still and judges what waited together: people wait up to a minute longer | Tried: 60 of 1,060 refused. At most 10 requests at once per channel and worker; 12 shortens the wait |
| 14 | Campaign numbers start over while the provider keeps its keys: the new campaign looks sent and nobody gets it | Rows 1, 3 |
| 15 | A message is added to an approved campaign: somebody outside the approved list gets it | Row 4 |
| 16 | An installation with campaigns approved before this ticket: the workers send them at the first start | Meant so: they were approved and wait. README says it |

## Test scope

**Status:** approved by the user (2026-12-28), with S1-S5 as answered below, the change of the test in S5 included.

| # | Case | Expected | Basis |
|---|---|---|---|
| **B1. What was approved stays** | | | |
| 1 | Keys of two campaigns; numbers started over; existing campaigns after the migration | Never the same key; the app can neither choose nor change it | Key; path 14 |
| 2 | As the owner: change each column of a message that is content, delete, empty (also through `people` and `campaigns`) | Refused, each column by itself; an empty table can still be emptied | Final |
| 3 | A final state changed to each other state | Refused; `queued` and `sending` move only along the arrows | Final; path 11 |
| 4 | A message added to an approved campaign | Refused; the approval itself still queues | Path 15 |
| 5 | Rights of `campaign_worker` and `campaign_app`, from the catalog and tried | Only what the design lists; the app still cannot touch a message | Role |
| **B2. A message is held by one worker** | | | |
| 6 | Take: none, 1, 10, 11 due; 20 takers at once; the other channel; lease just over, not yet over; clock forward and back | Each message to one taker; free again after 60 s, never stuck | K1, K2 |
| 7 | Every take | One row in `attempts`, committed before the request leaves | K9; path 2 |
| 8 | Result with the lease, after it, after another took over, twice | Written once; a late one changes nothing | K8 |
| 9 | Connection lost at each statement of taking and writing | Wholly or not at all; the message is finished later | Path 2 |
| **B3. Slots** | | | |
| 10 | Answers: 200, 200 cut off or of another shape, 400, 409, 422, 429, 500, 503, timeout, dropped, redirect | As in the design; one request at the provider each | K6, K7; path 1 |
| 11 | 50 takers at once, both channels | Slots at least 10.5 ms apart, at most 25 ms ahead; channels independent | R1, R2 |
| 12 | Clock forward and back, by less and more than 1 s; after an idle hour; worker that dies with the lock | No bunch; goes on after about 1 s | R4; path 4 |
| 13 | A slot missed by a slow check or a slow commit | A new slot and a new check | R4; path 3 |
| **B4. One message from the queue to the provider** | | | |
| 14 | Every attempt of a message | Same key, address and text | K4 |
| 15 | The answer is lost, then tried again | One delivery, `sent` | Path 1 |
| 16 | Permission withdrawn: before taking, while waiting for the slot, before the second try; the other channel; given back | `skipped`, provider not called; the other channel is sent | K3 |
| 17 | Withdrawn after an attempt with a lost answer, a 503, a crash, a 429 | `uncertain`; after a 429 `skipped` | Rule 6 of `DECISIONS.md` |
| **B5. The process** | | | |
| 18 | Killed before the request, during it, after the answer (process of its own, through `main.go`) | The other finishes; one delivery | K7 |
| 19 | Database or provider away for some seconds, at the start and while sending | Goes on by itself; nothing lost | Path 2 |
| 20 | Three campaigns at once, 4 workers, race detector | Each person their own text, name and address; nobody else anything | Path 8 |
| 21 | 1, 2 and 4 workers; workers added and killed | At most 100 in any second at the door of the provider and in its records, per channel | R3, R5 |
| 22 | SIGTERM while sending, while idle, twice | Takes nothing new, finishes what it holds, ends with 0 within 20 s | K10 |
| **B6. The marketer sees it** | | | |
| 23 | `GET /api/campaigns/{id}` and the page: nothing sent, some, all but one, all; every final state | "Gönderim sürüyor" until the last message is final, then "Gönderim tamamlandı", with the number in each state | K11; path 9 |
| 24 | The page while sending, at the end, after a failed read, after leaving it | Read again every second; stops when completed or left; goes on after a failed read | S4 |

- **By hand:** `docker compose up --build` on the present volume, a brief to the end with 2 workers, one of them killed; no transaction open during a request (`pg_stat_activity`); speed and load on the database.
- **Mutation list:** faults for every rule of B1-B4 and the constants of the slots; the rename of the comment below.
- **By the main session:** a race, an order of work and a mixed-up message planted in the worker.
- **6 behaviors**, 12 commits, and one each for compose, the mutation list and pinning tests.

**Not supported**

- 429, 503 and lost answers are tried again only when the lease ends, up to 60 s later, and without an end: 12. Until then compose runs the provider without random errors.
- `uncertain` is not cleared up by asking the provider: 12.
- No stop: 12. Speed, numbers per channel and SSE instead of a read every second: 13.
- Campaigns are sent in the order of their approval; a small one waits for a large one before it.
- If the database takes more than about 25 ms for a slot and a check, nothing is sent until it is faster: slow rather than too fast.

**Questions**

| # | Question | Approved answer |
|---|---|---|
| S1 | What is added to campaign + person + channel in the key? | A random UUID of the campaign, made when it is created |
| S2 | As whom does the worker log in? | A role of its own, `campaign_worker`. An approved test says that `campaign_app` may not change a message; with one role that test and the protection would go |
| S3 | A message with an unknown result whose person has withdrawn the permission: which state until 12 can ask? | `uncertain`, not sent again. "Skipped" could be false |
| S4 | How does the marketer see that a campaign is completed? | One line with the numbers on the campaign page. The page reads the campaign again every second until it is completed (changed at the wish of the user; the AI had proposed a reload by hand) |
| S5 | May a message be added to an approved campaign? | No. One approved test adds it that way to prepare its data (`internal/db/rights_test.go:19`); two statements would change places, with `Test-Change-Approved` |

## Matrix

Filled with the scope; numbers are rows of the test scope and become names of tests in review.

| Action | Twice | At once | Answer lost | Cut off | Slow database | Restart | Clock moved | Stale data | At the limit |
|---|---|---|---|---|---|---|---|---|---|
| Take: `UPDATE messages`, `INSERT INTO attempts` | 6 | 6 | 9 | 9, 18 | tried: 2% of commits 1.5 s, most 96 | 18, 19 | 6 | 6 | 6 (10 and 11 due) |
| Slot: `UPDATE send_slots` | 11 | 11 | 9 | 12 | 13 | 19 | 12 | 13 | 11, 21 |
| Hand over: `POST /messages` | 15 | 18 | 10, 15 | 10, 18 | tried: provider stands still 1 s, 60 of 1,060 refused | 18, 19 | 6 | 16 | 21 |
| Result: `UPDATE messages`, `UPDATE attempts` | 8 | 8 | 9 | 9, 18 | 8 | 18 | 8 | 8 | none: at most 10 of a channel are written at once |

## Comments

- **2026-12-28, for the extension of the mutation list.** Two faults share the name "an SMS of 161 characters": `tools/mutation/list_content.go:79` and `list_provider.go:94`. `caught.tsv` goes by the name, so the known test of one replaces that of the other and all tests of the package run. The result is right, it only takes longer. Rename the one of the provider, for example "the provider takes an SMS of 161 characters". Asked for by the user.
- **2026-12-28, the page while sending.** The AI proposed that the marketer reloads the page. The user asked whether data could be read at intervals instead and what it would cost; the page already does that while a segment is prepared. The user chose a read every second.
