# 03: From a clear brief to a segment

**What to build:** The marketer writes a clear brief; the mock LLM proposes a segment with tools; the screen shows readable conditions and the number of people.

**Blocked by:** 02 (Segment rule), 21 (Database role, seed switch and audit)

**Status:** ready-for-agent

- [ ] When the brief is sent, the backend opens the campaign record; Claude has no tool for creating a campaign or sending
- [ ] The LLM interface is shared by the mock and the real implementation; in the segment stage only `propose_segment`, `ask_clarification` and `report_unsupported` are defined
- [ ] The LLM produces a flat list; the connecting layer turns it into a tree. Several roots, a cycle and a missing parent are rejected
- [ ] The tree is built anew for every LLM response, stays inside the function that builds it and is not used after `segment.New`; the rest of the code sees only a `segment.Rule`. Two briefs handled at the same time do not affect each other's rule, and this is tested
- [ ] The first rule the backend finds valid is final. For an invalid rule the errors go back to the LLM, which can correct it; the loop ends after 5 steps and the screen shows an understandable error
- [ ] Neither personal data nor a number of people goes to the LLM, and this is tested
- [ ] The brief is passed as untrusted data, separately from the system instructions
- [ ] The mock LLM recognizes patterns for city, number of days, cart, purchase, number of orders, spending and discount rate; when it does not recognize a brief it invents no segment and shows example briefs
- [ ] The screen says that the mock LLM is in use
- [ ] A rule that covers everyone (without conditions, or with the `Everyone` mark of 02) shows a prominent "everyone" warning; the numbers of selected and reachable people are shown together
- [ ] A stored rule is validated again every time it is read; an invalid record gives an error, selects nobody and does not become "everyone"
- [ ] Campaigns appear in the list and reopen where they left off when the page is refreshed
- [ ] A request that changes data and comes from another website is rejected; since there is no login, any page open in the browser could otherwise send one. Requests from the app itself work
- [ ] The size of a request body and the length of a brief are limited; above the limit nothing is stored, the LLM is not called and the screen shows an understandable error
- [ ] Counting people has a time limit; when it is exceeded, the query is cancelled in the database too and the screen shows an understandable error instead of a number

## Design

**Status:** approved by the user (2026-12-27), with every answer under "Questions". "Tried" means run on 2026-12-27 with a throwaway prototype outside the repository.

**Packages**

| Package | Responsibility |
|---|---|
| `internal/llm` (new) | The interface shared by the mock and Claude, and its types. No SDK, no segment. |
| `internal/composer` (new) | System prompt, the three tools, the loop, flat list to `segment.Rule`. Knows neither HTTP nor SQL, so it cannot reach a person or a count. |
| `internal/mockllm` (new) | The mock: reads the brief from the request like Claude does, answers with tool calls. |
| `internal/db` | Table `campaigns`, attempts, the stored form of a rule. |
| `internal/httpapi`, `web` | Endpoints and two screens. `main.go` chooses the mock. |

**LLM interface**

```go
type Client interface{ Respond(ctx context.Context, r Request) (Response, error) }
type Request struct { System string; Tools []Tool; Messages []Message } // Tool: Name, Description, Schema
type Message struct { Text string; Results []ToolResult; Assistant *Response } // exactly one is set
type Response struct { Calls []ToolCall; Raw any } // ToolCall: ID, Name, Input (raw JSON)
type ToolResult struct { CallID, Content string; IsError bool }
var ErrNotRecognized error // only the mock returns it
```

- One call is one step; the loop is ours and the same for both. `Raw` belongs to the implementation: Claude's thinking blocks must go back unchanged, so 06 keeps the SDK message there and the loop only carries it. A cut-off or refused response is an `error` of the implementation (06).
- `System` is a constant. The brief goes only into the first message, as a JSON string with its source, next to today's date.

**Loop** (at most 5 responses)

| Response | What happens |
|---|---|
| `propose_segment`, invalid | Every problem goes back as `{item, code, message}`, with the LLM's own item id |
| `propose_segment`, valid | Done. The first rule the backend finds valid is final; the LLM is not called again and sees no number |
| No tool call | It is told to call one tool |
| `ask_clarification`, `report_unsupported` | Done, with the text |
| Several calls, unknown tool, unreadable input | An error result for every call |

Whether the number of people is right is the marketer's decision. An LLM that saw it could loosen a correct rule because it selects nobody. The people are counted for the screen only, outside the loop. An error of the LLM ends the loop.

**Flat list:** `{everyone, items}`. A group is `{id, parent, connective}`, a condition `{id, parent, field, operator}` plus the one value its operator takes: `cities`, `number`, `amount_tl`, `date`, `from`/`to`, `last_days`. Amounts are in lira and converted by us. Anything that does not belong to the item is an error and is never dropped: in the prototype 500 lira written into `number` silently became 5 lira. An empty list without `everyone` is an error.

**Campaign:** `POST /api/campaigns` stores the brief as `preparing`, starts the loop in the background and answers with the id at once; from then on the browser is not needed. The page asks for the state until there is a result. `POST /api/campaigns/{id}/segment` ("Tekrar dene") claims a new attempt on the same campaign. An attempt works for at most 60 s and ends in the database after 70 s: two never run at once, and a result from an ended attempt is refused. A panic in the background becomes `failed` instead of stopping `api`.

`preparing` → `ready`, `question`, `unsupported`, `not_recognized` or `failed`. `preparing` past its end is shown as interrupted. On an orderly stop `api` cancels its attempts and sets their end to now, so they can be tried again at once; only after a crash does the marketer wait for the end. Every state but `preparing` and `ready` can be tried again. Nothing is retried by itself.

`GET /api/campaigns`, `GET /api/campaigns/{id}` (brief, state, conditions), `GET /api/campaigns/{id}/recipients` (counted now, so a slow count does not hide the campaign), `GET /api/llm` (mock or not, example briefs).

**Mock:** Recognizes whole phrases. Every remaining word must be on a short list of harmless words, otherwise the brief is not recognized. "kadın", "dışındaki", "veya" between conditions, "sadece SMS" and "yaşamayan" are thus refused without a rule for each.

## Test scope

**Status:** approved by the user (2026-12-27). "K": position of the acceptance criterion.

| # | Case | Expected | Basis |
|---|---|---|---|
| **Process (`cmd/api`)** | | | |
| 1 | `run()` with settings and a listener from outside, real PostgreSQL, real HTTP `GET /api/people/count` | 5000; the query ran as `campaign_app`; no connection of the owner is left; `run()` ends without an error when stopped | Decided by the user; pinning |
| 2 | Through `run()`: brief, segment, page data, list | The conditions and numbers of the brief; the mock is named as in use | K1, K8, K9, K12 |
| **Rule texts (`internal/segment`)** | | | |
| 3 | A value out of range, for every field and operator that takes one | The message names the accepted range | K5, Q1 |
| 4 | A range of one day, for every sentence that takes a range | "5 Kasım 2025 tarihinde" | Q13 |
| **Flat list to rule (`internal/composer`)** | | | |
| 5 | Every field with every operator, with its value and period; nested groups | The same rule as built by hand | K3 |
| 6 | Several roots, no root, cycle beside the root, self parent, missing parent, parent is a condition, root is a condition, repeated or empty id | Rejected; the problem names the item | K3 |
| 7 | For every field and operator: each value key that does not belong, no value, two values; a group with a condition's key; unknown key; text after the JSON | Rejected, nothing dropped | K3 |
| 8 | Lira: 500; 10.55; 10.555; `1e9`; negative; above 100 million | 50,000 and 1,055 cents; the rest rejected | K3 |
| 9 | `everyone`; `everyone` with items; empty list | `Everyone()`; rejected; rejected | K10 |
| 10 | Violations of `segment.New` in nested groups | Reported with the LLM's item id | K5 |
| 11 | Many briefs with different rules at the same time, repeatedly | Each gets its own rule | K4 |
| **Loop (`internal/composer`), with a scripted LLM** | | | |
| 12 | Invalid, then corrected | The corrected rule; the second request holds the errors, and the first response with its `Raw` unchanged | K5 |
| 13 | Five invalid; five without a call; valid in the first; valid only in the fifth | Error after exactly 5 calls; the same; accepted after exactly 1 call; accepted | K5, Q15 |
| 14 | Two calls in one response, a sending tool, unreadable input | Error result for every call, no rule | K1, K2, Q12 |
| 15 | Invalid, then a question; invalid, then unsupported | The question; the reason | K5, Q4 |
| 16 | The tools of every request | Exactly the three names; the schema lists every field and operator of `segment` | K1, K2 |
| 17 | A brief that contains instructions, quotes and JSON | `System` and the tools equal those of any other brief; the brief is one JSON string in the first message | K7 |
| 18 | People with distinctive names, emails and phones, real database, a first proposal that is invalid; the packages `composer` imports | No person and no count in any request; neither `db` nor `httpapi` | K6 |
| 19 | The LLM fails; the time limit passes | The loop ends with that error, no further call | K5 |
| **Mock (`internal/mockllm`), through the loop** | | | |
| 20 | Every pattern: city (all 81, with suffixes, several), cart and purchase in and not in the last N days, orders and spending (at least, at most, exactly, with and without a period), discount as `%` and "yüzde"; everyone; combinations | The expected rule | K8 |
| 21 | Partly understood or unknown briefs: gender, "dışındaki", "veya" between conditions, "hafta sonu", one channel, a field twice, no audience, 9999 days, an injection | Not recognized, no rule | K8, Q10 |
| 22 | The example brief of the case | The question of 04, no rule | K8, Q4 |
| 23 | Every example brief shown on screen | Gives a segment | K8 |
| **Database (`internal/db`)** | | | |
| 24 | Every kind of condition stored and read | The same rule | K11 |
| 25 | Stored rule damaged: unknown version, unknown key, empty group, invalid value, `null`, `{}` | Error, never "everyone"; the campaign is still listed | K11 |
| 26 | Rights on `campaigns` | `SELECT`, `INSERT` of the brief, `UPDATE` of the attempt and result; changing a brief, `DELETE` and the rest are refused | Rule in `CLAUDE.md` |
| 27 | Every state tried again; 20 claims at once | Allowed as designed; one wins | Q3 |
| 28 | A result after the attempt ended, or from an earlier attempt | Refused, the campaign does not change | Q3 |
| 29 | The count is blocked and its limit passes; the same without our cancelling | Error; the query is gone from the server; `statement_timeout` ends it | K15 |
| **HTTP (`internal/httpapi`)** | | | |
| 30 | Every endpoint in every state; unknown id; a second request while preparing | The state with its Turkish text; 404; 409 | K12 |
| 31 | Every route that changes data: another site, another port, `Origin: null`; the app itself; no headers | 403 and nothing stored; works; works | K13 |
| 32 | Brief of 2,000 and 2,001 characters (Turkish letters, emoji); empty, only spaces, NUL; body above 16 KB; not JSON | Stored; rejected with a Turkish text, nothing stored, LLM not called | K14 |
| 33 | The browser leaves before the answer; `api` is stopped in the middle, through `run()`; the LLM code panics | The attempt still finishes; interrupted and ready to be tried again at once; `failed`, `api` goes on | Q2, Q3 |
| 34 | The count times out | An error text, no number; the campaign and its conditions still open | K15 |
| **Screens (`web`)** | | | |
| 35 | Start page: list, brief form, mock notice; sending; every error of 32 | The campaign page opens; the error is shown and the text stays | K9, K12, K14 |
| 36 | Campaign page in every state, interrupted included | Conditions with selected and reachable numbers; question or reason with the advice to change the brief; examples; "Tekrar dene" where allowed | K5, K8, K10 |
| 37 | Everyone, by mark and by result; almost everyone; nobody | Prominent warning; no warning, both numbers; a clear "0 kişi" notice with the advice to change the brief | K10, Q6 |
| 38 | Opened while preparing | Refreshes itself until there is a result | K12 |

### Added when the ticket was closed

**Status:** approved by the user (2026-12-27). 40 is a fix, test first. 41-45 protect behavior that is there (pinning): each is shown to fail with a planted fault. If one fails on the code as it is, work stops and the main session is asked.

| # | Case | Expected | Basis |
|---|---|---|---|
| 40 | The LLM sends a question or a reason with NUL, U+FFFD, invalid UTF-8 or a lone surrogate, or with 1,001 characters; 1,000 characters (Turkish letters, emoji) | An error for the call goes back to the LLM and a corrected text is accepted; 1,000 are accepted and shown whole. An LLM that never corrects it: after 5 steps the campaign is `failed` and can be tried again, never stuck in `preparing` | K5, user |
| 41 | Conditions without a time in the mock, through the loop and over HTTP: cart (added, not added), purchase (did, did not), order (gave, did not give), cart and no purchase; each alone, with a city, and beside a condition with a time | Never "all time" in silence and no rule: not recognized, or the question for "did not shop" after a cart with a time. Order count and spending without a time: a rule whose text says "Tüm zamanlarda" | K8, user |
| 42 | 48 different briefs at the same time over HTTP | Each campaign has the conditions of its own brief | K4 |
| 43 | HTML in a question, a reason and the text of a condition on the campaign page | Shown as text, no element is made | K7, user |
| 44 | The database refuses the result of an attempt; it blocks the result for longer than the write may take | `api` goes on serving; the campaign is `preparing`, no half result is stored; once the attempt has ended it is interrupted and a new attempt gives the rule | K12, user |
| 45 | The process is killed (SIGKILL) in the middle of an attempt and started again | The brief is there; before the end of the attempt a new one is refused (409); after it the campaign is interrupted and a new attempt gives the rule | K12, user |
| 46 | A key for each brief: the page sends a UUID in the header `Idempotency-Key`; it is stored with the campaign (migration 005) and unique. The cases are below | A marketer who wants one campaign gets one, however often the request arrives | User; no double sending |
| 47 | The reference of the comparison test: an event after today and "the last N days", for every field that takes them | Not counted, as in the rule; existing lines change with `Test-Change-Approved` | User |

| 46: the same request | Expected |
|---|---|
| Again with the same key and brief, after the answer was lost | 200 with the id of the first campaign (the first time 201); one campaign, the LLM is asked once |
| 20 at the same time with the same key | One campaign, one attempt, every answer has its id |
| Again after the first one has failed, has a question or was interrupted | The first campaign, unchanged; no new attempt |
| The same key with another brief | 409 with a Turkish text; nothing is stored, the first campaign does not change |
| Another key with the same brief | A second campaign: this may be on purpose |
| No key | As before: stored. The page always sends one |
| A key that is no UUID | 400 with a Turkish text; nothing is stored |
| The page: sent again after an error with the same text; with changed text; a new brief after a success | The same key; a new key; a new key |
| A database that already has campaigns | Migrated, they stay as they are. The app may add a key but not change it |

**Checked by running:** the flow in a browser with `docker compose up`, a restart in the middle of an attempt, an existing volume, `make test`, `make test-mutation`. The mutation list gets the changed lines of `internal/segment` and the faults of the flat list (a value under the wrong key, a cycle, a dropped key).

**Expected commits, about 26:** documents (2); `run()` takes its settings (refactor, pinning test); then a test and a code commit each for: rule texts (3-4), flat list (5-11), loop (12-19), mock (20-23), stored rule and table (24-26), attempts (27-28), endpoints with the wiring (2, 30, 33), limits (29, 31, 32, 34), start page (35), campaign page (36-38); stubs (1), mutation list (1). This is above the guide of 20: see Q14.

**Tried**

- The loop, the flat list with 20 inputs and the mock with 24 briefs, through the real `segment.New`: as designed, except for the lira finding above. A number of days under `number` and a condition's key on a group were accepted too; tests 7 and 8 come from this.
- On the seed: 269 of 4,418 for the example brief in its clear form, 1,087 for "at least 3 orders in 90 days", everyone recognized.
- Of 20 simultaneous claims one wins; late results are refused; changing a brief or deleting is refused by the database.
- Preparing in the background: the brief is answered in 2 ms and finishes although the browser left before reading the answer; a panic becomes `failed`; an orderly stop takes 2 ms and allows a new attempt at once, a crash does not.
- When our time limit passes, `pgx` cancels the query on the server too (gone within 50 ms); `statement_timeout` alone also ends it.
- `CrossOriginProtection` refuses another site, another port and `Origin: null`. A client without those headers is let in: it is not a browser.
- 2,000 emoji written as JSON escapes exceed 16 KB; browsers send them as they are and fit.
- Test 1 with the real `run()`.
- **Not tried:** the schema against the real Claude API (06), the endpoints put together, the screens.

**Gaps**

- The mock never corrects a rule; correction is tested with a scripted LLM only.
- The mock knows days only ("son 2 hafta" is refused), no OR between conditions, no dates, no "largest order".
- After a crash (not an orderly stop), "Tekrar dene" appears only when the 70 s of the attempt have passed.
- The LLM cannot notice from the numbers that it misread a brief: a valid but wrong rule is caught by the marketer, who sees conditions and numbers, and measured by the eval (17). 60 s is a guess until 06 measures it.
- A campaign does not record whether the mock or Claude made it; 06 has to add that before both can exist in one database.
- An API key has no effect before 06; the mock runs and the screen says so.
- Campaigns cannot be deleted, and the list is not split into pages.
- A site that points its own name at 127.0.0.1 (DNS rebinding) counts as the app itself; there is no list of accepted host names.

**Questions**

| # | Question | Approved answer |
|---|---|---|
| Q1 | Do violations state the accepted range? | Yes ("1-3650 gün"). No existing test changes |
| Q2 | Inside the request or in the background? | In the background, started by the request that stores the brief. There is no state in which a campaign is stored but not started |
| Q3 | A campaign cut off by a restart? | Interrupted, "Tekrar dene" on the same campaign: at once after an orderly stop, after at most 70 s after a crash. Nothing by itself |
| Q4 | `ask_clarification` and `report_unsupported` in 03? | Plain text and the advice to change the brief. The mock already asks for the example brief of the case, because it must neither guess nor say it did not understand |
| Q5 | How is the rule stored? | `jsonb`, our own format with a version, read only through `segment.New` |
| Q6 | Which numbers go to the LLM? | None (follows from Q15) |
| Q7 | Longest brief and body? | 2,000 characters, 16 KB |
| Q8 | Time limit of the count? | 5 s, and `statement_timeout` of 6 s on every connection of the app |
| Q9 | Requests from other websites? | `http.CrossOriginProtection` in front of every route |
| Q10 | A brief the mock understands only in part? | Not recognized |
| Q11 | Is an unrecognized brief stored? | Yes |
| Q12 | Several tool calls in one response? | None is run, the error counts as a step |
| Q13 | A one-day range? | "5 Kasım 2025 tarihinde" |
| Q14 | About 26 commits against a guide of 20? | Decided by the user: one ticket |
| Q15 | When is a segment final? | Decided by the user: the first rule the backend finds valid |

## Test report

Written on 2026-12-27, after the rule "Test report" of `CLAUDE.md`. "Planted": the main session put the fault into a copy outside the repository on that day and saw the test fail. "Not tried": the fault was not planted; the test was committed before its code (`Red-Test`).

**Not covered**

| Case | What happens | Why there is no test |
|---|---|---|
| The LLM sends a NUL in a question or a reason | **Bug.** PostgreSQL refuses the text, the campaign stays "preparing" for up to 70 s, then "interrupted" | Missed; found while this report was written |
| The LLM sends a very long question (500,000 characters tried) | It is stored and shown in full | Missed; no limit was decided |
| A purchase without a time ("Alışveriş yapan müşterilere") in the mock | Not recognized (tried by hand); only the cart is in the test list | Missed; the rule itself refuses it (`flat_test.go:276`) |
| Many different briefs at the same time over HTTP | Each keeps its own rule (48 at once, tried by hand); the tests cover `ParseRule` only | One layer only |
| The database fails while a result is stored | The campaign is interrupted after at most 70 s | Not in the scope |
| `api` is killed, not stopped | The same; the state after it is tested, the kill is not | Checked by hand only |
| The same brief sent again after its answer was lost | **Gap.** A second campaign; with both approved a person gets the message twice | Missed; closed in this ticket with a key for each brief (user) |
| The same brief sent from two tabs or browsers | Two campaigns; the same effect if both are approved | May be on purpose; a warning at approval is proposed for 05 |
| Very many briefs at once | No upper limit on preparations | Not in the scope; costs money from 06 on |
| HTML in a question or a reason on the screen | Not tried; only the brief is tested | One layer only |
| The real Claude: does it obey an injection, does it take our schema | Unknown | 04 (trial) and 06 (eval) |

**Covered**

| Test | Case and expected result | Breaks when | Criterion |
|---|---|---|---|
| `composer/flat_test.go:179` | Every field with every operator and period gives the rule built by hand | A pair is missing or read wrongly (not tried) | 3 |
| `composer/flat_test.go:229` | Nested groups, parent anywhere in the list | Order or nesting is lost (not tried) | 3 |
| `composer/flat_test.go:253` | Several roots, no root, cycles, missing parent, repeated or empty id: refused, item named | mutation list: cycle | 3 |
| `composer/flat_test.go:276` | A key that does not belong, no value ("cart in the last days" without days), two values, unknown key: refused, nothing dropped | An extra key is dropped (planted); a missing value is let through (planted) | 3, 5 |
| `composer/flat_test.go:348` | 500 and 10.55 lira become cents; 10.555, 1e9, -1, above the limit are refused | Lira are taken as cents (not tried) | 3 |
| `composer/flat_test.go:370` | Everyone only if said; with items or as an empty list refused | An empty list means everyone (not tried) | 10 |
| `composer/flat_test.go:383` | A problem deep in the tree carries the id of the LLM | The wrong item is named (not tried) | 5 |
| `composer/flat_test.go:408` | 64 lists at once, 200 times: no rule mixes with another | State is shared (not tried) | 4 |
| `composer/loop_test.go:76` | An invalid rule goes back with its error and is corrected | An invalid rule is accepted (planted) | 5 |
| `composer/loop_test.go:108` | Ends after 5 answers; the first valid rule is final | 6 steps (planted) | 5 |
| `composer/loop_test.go:138` | An answer without a call: told to call a tool | The hint is missing (not tried) | 5 |
| `composer/loop_test.go:149` | Two calls, a sending tool, unreadable input: none is run | The first of two calls is run (planted) | 1, 2 |
| `composer/loop_test.go:189` | A question or a reason ends the loop, without a rule | An invalid rule is accepted (planted) | 5 |
| `composer/loop_test.go:268` | Exactly three tools, the schema lists every field and operator | A fourth tool is offered (not tried) | 2 |
| `composer/loop_test.go:303` | A brief with instructions changes neither the system prompt nor the tools | The brief goes into the system prompt (planted) | 7 |
| `composer/loop_test.go:340`, `:384` | No name, email, phone or count in a request; no import of the database | An invalid rule is accepted (planted) | 6 |
| `composer/loop_test.go:416` | An error or a late answer of the LLM ends the loop | A late answer is taken (planted) | 5 |
| `mockllm/mock_test.go:61`, `:70`, `:129` | 81 provinces, every phrase, everyone | A phrase is read wrongly (not tried) | 8 |
| `mockllm/mock_test.go:143` | 29 briefs are not recognized: women, a cart without a time, "or", injections | A word is ignored (not tried) | 8 |
| `mockllm/mock_test.go:186`, `:203` | The brief of the case gives a question; every example gives a segment | Not tried | 8 |
| `mockllm/audience_test.go:44`, `:56`, `:70`, `:84` | "Herkese" beside a condition and a total with an unclear period are refused, clear ones accepted | Failed in the blind check before the fix (`08d3643`) | 8 |
| `segment/ranges_test.go:25`, `segment/one_day_test.go` | An error names the accepted range; one day reads as one day | mutation list | 5 |
| `db/campaigns_test.go:103` | Every kind of rule is read back as stored | A value is lost (not tried) | 11 |
| `db/campaigns_test.go:128` | The list shows every campaign, newest first | Not tried | 12 |
| `db/campaigns_test.go:155` | 19 damaged rules: an error, nobody selected, never everyone | A damaged rule becomes everyone (planted) | 11 |
| `db/campaigns_test.go:212`, `db/role_test.go:76` | The app cannot change a brief or delete a campaign | A right too many (not tried) | rights |
| `db/parameters_test.go:51` | Values of a rule reach the database as parameters only | A city is written into the SQL (planted) | 1 |
| `db/attempts_test.go:43`, `:91` | Which states may be tried again; one of 20 claims wins | A claim while one runs (planted) | 12 |
| `db/attempts_test.go:125`, `:148`, `db/new_attempt_test.go:9` | An ended attempt can be repeated at once; a late result is refused; 70 s | A late result is stored (planted) | 12 |
| `db/blocked_test.go:18`, `httpapi/limits_test.go:160` | A blocked count ends, also in the database; the screen gets an error, no number | Not tried | 15 |
| `db/upper_bound_test.go:59` | The last N days end with today | mutation list | review |
| `httpapi/limits_test.go:35` | Another site or port gets 403 on both routes and changes nothing; the app works | Other sites are let in (planted) | 13 |
| `httpapi/limits_test.go:94` | 2,000 characters pass, 2,001 do not; 16 KB; not JSON; the LLM is not asked | The length is not checked (planted) | 14 |
| `httpapi/blank_test.go:46`, `:94` | Invisible or broken text is refused before the LLM; visible text is stored unchanged | A blank brief is let through (planted) | 14 |
| `httpapi/campaigns_test.go:136`, `:173` | Every state with its text and its endpoints; an error of the LLM is not shown word for word | Not tried | 12 |
| `httpapi/pins_test.go` | 60 s of work, the mark of everyone, today's date, a brief after the stop | Planted in the agent review of 03 | 5, 10 |
| `cmd/api/campaigns_test.go:75` | The real process: brief, conditions, 269 of 4,418, list | Not tried | 1, 8, 9, 12 |
| `cmd/api/campaigns_test.go:173`, `:197`, `:244` | The browser leaves; the process stops; the LLM code panics | The panic is not caught (planted) | 12 |
| `web/src/views/StartView.test.ts` | List, mock notice, sending, every error keeps the text | Not tried | 9, 12, 14 |
| `web/src/views/CampaignView.test.ts` | Every state, conditions with both numbers, warning of everyone, "0 kişi", refreshing | Not tried | 5, 8, 10, 12, 15 |

## Comments

- **2026-12-27, when a segment is final (Q15):** The AI first proposed that the LLM sees the number of people and decides itself when it is done. When the user asked to discuss it, the AI saw that an LLM could loosen a correct rule that selects nobody, and changed its proposal to "the first rule the backend finds valid is final". The user accepted: the marketer decides, and the LLM deciding that it is done was what had made them doubt the first proposal.
- **2026-12-27, number of commits (Q14):** The AI laid out one ticket (about 26 commits), a split (14 and 14) and merged behaviors (about 20, above 200 lines each). The user chose one ticket.
- **2026-12-27, preparing in the background (Q2) and interrupted campaigns (Q3):** The AI first proposed two requests, with a state "new" between them. The user asked to weigh the background against it and to look at a campaign left in "new" when the browser closes. The AI tried the background and changed its proposal: "new" disappears, and the page has to ask for the state in both cases. The user chose the background because it makes the campaign easier to follow and costs no simplicity. The user also accepted the wait of at most 70 s after a crash, and Q1 as proposed.
- **2026-12-27, criteria changed with the approval:** "The result of `propose_segment` contains only the number of people" became "Neither personal data nor a number of people goes to the LLM", and "the first rule the backend finds valid is final" was added (Q6, Q15).
- **2026-12-27, agent review:** The main session found that jumping through the browser history from one campaign to another left the page of the first one open (`d5d683f`, `c6fbf72`), and planted faults of its own that five times went uncaught: the 60 s of work, the 70 s of a first attempt, "everyone" in the numbers, today's date for the LLM and a brief that arrives after the stop (pinned in `a1c944d`).
- **2026-12-27, commits still not settled:** The AI presented 34 commits, more than the about 26 planned, some above 200 lines. The user said that the commit issue is not solved and asked for an agent with a separate context to research the commit process and come with one clear method. The outcome goes to `DECISIONS.md` once the user has decided.
- **2026-12-27, blind check:** At the user's wish an agent that saw neither the code nor its tests wrote 49 tests from the approved scope and design. 47 passed. It found that the mock drops "herkese" in "Ankara'daki müşterilere ve herkese" (a bug: partly understood means not recognized, Q10), that a period before a second total ("Son 90 günde en az 3 sipariş veren ve en az 5.000 TL harcayan") is silently not applied to it, and that a brief of only invisible characters or with invalid UTF-8 is stored. Of the five faults that had gone uncaught before, its tests caught three.
- **2026-12-27, the mock refuses two more kinds of brief:** The user approved that "herkese" beside a condition and a total without a period after a condition with one are not recognized; 04 turns the second into a question.
- **2026-12-27, empty and broken briefs:** The AI proposed to leave briefs of only invisible characters or with invalid UTF-8 as they are. The user rejected that: they are stopped before they reach the LLM, because cost matters.
- **2026-12-27, the checks beyond 03:** The AI had named the blind check together with planted faults for 04 only. The user objected: if a benefit was seen and measured, it should be weighed for all other processes too. The AI proposed both for every ticket that changes behavior, and a blind check of 02; the user approved (`DECISIONS.md`).
- **2026-12-27, fixes after the blind check:** The mock (`6939687`, `08d3643`) and empty or broken briefs (`6d5b60c`, `b084723`). The two blind tests that had failed pass now.
- **2026-12-27, blind check of 02:** 600 random rules agreed person by person with an oracle written from the documents alone (93,000 tokens, about 3 minutes). Two findings, neither reachable with the data of today: "in the last N days" has no upper bound, so an event dated after today would count, and the days before autumn 2016 start at UTC+3 too, an hour off in winter.
- **2026-12-27, the example brief of the case** stays word for word in the test of the mock; the user approved.
- **2026-12-27, events after today:** The AI proposed to write the missing upper bound of "in the last N days" down as a known limit only. The user wanted it weighed. The AI tried the bound in a clone (10 lines, every test of the database passes) and proposed to add it; the user approved, test first (`cfc652e`, `c11d830`, `1ffb30e`). Conditions without a period still count a future event. The hour before autumn 2016 stays a known limit.
- **2026-12-27, closing session, found while writing the test report:** A NUL in a question or a reason of the LLM cannot be stored: the campaign stays "preparing" for up to 70 s (reproduced over HTTP). The text has no upper limit either; 500,000 characters were stored. The AI proposes to treat both like any invalid input of a tool: the error goes back to the LLM, at most 1,000 characters. Tried in a copy: after five such answers the campaign is "failed" and can be tried again. Awaits the user.
- **2026-12-27, a brief sent again:** The AI had called a second campaign harmless because nothing is sent without an approval. The user questioned it, and it turned out to be a gap: see `DECISIONS.md`, "A brief sent again opens no second campaign".
- **2026-12-27, the reference of the comparison test:** It counted events after today in "the last N days", which the code no longer does. The AI proposed to correct it; the user approved the change of these existing test lines.

## Handoff

- **State:** built and reviewed by the agent, `c5e8916..1ffb30e`; the hooks `1a2e6d7` and `c83b243` are apart from the ticket. `make test` and `make test-mutation` pass on `main` (2026-12-27 evening). **The user has not reviewed yet** and does so on their own, so the criteria are unticked and the status is not `done`.
- **Start of the review:** `docker compose up --build`, then "Try it" in `README.md`. For line by line: `internal/composer`, `internal/httpapi/jobs.go`, `internal/db/campaigns.go`, `internal/db/segment_sql.go`.
- **A finding of the user:** fixed test first by a new Sonnet subagent on a branch `ticket/03` made from `main` and merged with `--no-ff`; the hook refuses tests and code on `main`. Then `make test` and `make test-mutation`.
- **On approval:** tick the criteria, set `done`, add the user's findings to `## Comments` and to `README.md` where needed, shorten this section to what 05 needs, one `docs:` commit, starting prompt for 05, which is next in the new order. Do not start 05.
- **Worth a look, not decided:** the reference of the comparison test (`lastDaysStart` in `internal/db/compare_reference_test.go`) has no upper bound for "the last N days". It never matters with the seed; adding it changes an existing test line.
- **For 05, first ticket under the new rules:** branch `ticket/05`, a design note, a scope of behaviors, two subagents, planted faults, blind check. A test commit contains the stub, so the scope or design has to give the signatures: the agent that writes the tests sees no code.
- **Blind check, how it worked:** a folder outside the repository with the ticket (without its review record), `DECISIONS.md`, `GLOSSARY.md`, the output of `go doc -all` and a script that copies the tests into a hidden clone without the existing tests and runs them. The faults that had gone uncaught are not told to the agent.
- **Versions waiting for their 7 days:** `vue-router` 5.7.7 from 2026-12-31, `pgx` 5.14.1 from 2027-01-02.
