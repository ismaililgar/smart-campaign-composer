# 03: From a clear brief to a segment

**What to build:** The marketer writes a clear brief; the mock LLM proposes a segment with tools; the screen shows readable conditions and the number of people.

**Blocked by:** 02 (Segment rule), 21 (Database role, seed switch and audit)

**Status:** done

**Actual:** 2 h 15 min to build and review, 2 h 30 min to close (estimate of the closing: 0.5 h; the rest was the user's review, 16 more rows of tests and the rules that came from them)

- [x] When the brief is sent, the backend opens the campaign record; Claude has no tool for creating a campaign or sending
- [x] The LLM interface is shared by the mock and the real implementation; in the segment stage only `propose_segment`, `ask_clarification` and `report_unsupported` are defined
- [x] The LLM produces a flat list; the connecting layer turns it into a tree. Several roots, a cycle and a missing parent are rejected
- [x] The tree is built anew for every LLM response, stays inside the function that builds it and is not used after `segment.New`; the rest of the code sees only a `segment.Rule`. Two briefs handled at the same time do not affect each other's rule, and this is tested
- [x] The first rule the backend finds valid is final. For an invalid rule the errors go back to the LLM, which can correct it; the loop ends after 5 steps and the screen shows an understandable error
- [x] Neither personal data nor a number of people goes to the LLM, and this is tested
- [x] The brief is passed as untrusted data, separately from the system instructions
- [x] The mock LLM recognizes patterns for city, number of days, cart, purchase, number of orders, spending and discount rate; when it does not recognize a brief it invents no segment and shows example briefs
- [x] The screen says that the mock LLM is in use
- [x] A rule that covers everyone (without conditions, or with the `Everyone` mark of 02) shows a prominent "everyone" warning; the numbers of selected and reachable people are shown together
- [x] A stored rule is validated again every time it is read; an invalid record gives an error, selects nobody and does not become "everyone"
- [x] Campaigns appear in the list and reopen where they left off when the page is refreshed
- [x] A request that changes data and comes from another website is rejected; since there is no login, any page open in the browser could otherwise send one. Requests from the app itself work
- [x] The size of a request body and the length of a brief are limited; above the limit nothing is stored, the LLM is not called and the screen shows an understandable error
- [x] Counting people has a time limit; when it is exceeded, the query is cancelled in the database too and the screen shows an understandable error instead of a number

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
| 48 | The LLM sends a question or a reason of invisible characters only: one of every kind that a brief is refused for (row 32), alone, with spaces, all together; a visible text that holds such characters | An error goes back to the LLM, as in row 40; the visible text is kept | User: the marketer would see an empty question |
| 49 | The process is killed after the brief is stored and before its preparation starts; the page sends the brief again with the same key, before and after the restart | One campaign, the brief is kept, the LLM is not asked before; 200 with the same id; after the attempt it can be tried again and becomes ready | User |
| 50 | The connection to the database is lost while a result is stored: before the write arrives, and after it is stored but before the answer comes; also all connections at once | The app goes on. Not arrived: nothing is stored, "interrupted" after the attempt, trying again works. Stored: the campaign is ready with its own conditions, and nothing overwrites it | User |
| 51 | Sending fails on the start page (answer lost, 400, 409, 500); the change of page fails after a success | The list of campaigns is loaded again, so a stored brief is seen; text and error stay. The key of the brief stays | User: otherwise the marketer writes it again |
| 52 | The process goes on, but the answer of the database is lost after it stored (a) a brief, (b) a "try again"; the connection is cut, or stays open and silent | (a) An error; the same request again gives the first campaign, still one; it can be tried again after the attempt. (b) An error; again while the attempt runs 409, afterwards it works; the LLM is asked once per attempt that really runs. The app goes on | Found by the subagent of 49-51; tested because it leads to "sent twice" |
| 53 | The form is sent twice before the first answer (button, Enter) | Both requests carry the same key, so one campaign | Sent twice |
| 54 | SQL as text in a brief, a question, a reason and a city of the LLM | Kept and shown word for word, or refused (city); the tables stay | Steered |
| 55 | The numbers of several campaigns read many times at once, while campaigns change | Each answer has the numbers of its own rule | Wrong people: the marketer approves by these numbers |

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
| The page is loaded again before a brief that was not stored is sent again | The marketer has to write the brief again; nobody gets anything | The text lives in the page only; a known limitation |
| `api` is stopped while the database is silent | It needs up to 20 s, Docker kills it after 10 s. The brief stays; "interrupted" after the attempt, then try again; nothing half written | Measured by hand on 2026-12-28 with the real program, killed and not killed |
| The change to the campaign page fails | The error is shown in English; the brief is stored and in the list | Seen in the test of the key; the text itself is not checked |
| The page over plain http on another host name | The brief cannot be sent: `crypto.randomUUID` is missing there | Accepted by the user; `compose.yaml` listens on 127.0.0.1 only |
| The page in a real browser | The page tests run in a simulated one | Ticket 19 is good to have only; the user tries it in the review |

Closed by another ticket:

| Case | What happens | Closed by |
|---|---|---|
| The answer to a brief is lost and the brief is written again after a reload, in another tab, with a space more or after another brief | Two campaigns; if both are approved a person gets the message twice | 05: a separate confirmation at the approval |
| Everyday wordings in the mock | "Not recognized" for 84 of 86 clear briefs; no wrong rule in 150 | 04: a wider mock that asks about unknown words |
| Very many briefs at once | No upper limit on preparations; costs money from 06 on | 06: at most 5 |
| The real Claude: does it obey an injection, does it take our schema | It could propose a wrong, but valid, segment; the marketer sees the conditions | 04 (trial) and 06 (eval) |

**Covered**

| Test | Case and expected result | Breaks when | Criterion |
|---|---|---|---|
| `composer/flat_test.go:179` | Every field with every operator and period gives the rule built by hand | A pair is missing or read wrongly (not tried) | 3 |
| `composer/flat_test.go:229` | Nested groups, parent anywhere in the list | Order or nesting is lost (not tried) | 3 |
| `composer/flat_test.go:253` | Several roots, no root, cycles, missing parent, repeated or empty id: refused, item named | mutation list: cycle | 3 |
| `composer/flat_test.go:276` | A key that does not belong, no value ("cart in the last days" without days), two values, unknown key: refused, nothing dropped | An extra key is dropped (planted); a missing value is let through (planted) | 3, 5 |
| `composer/flat_test.go:348` | 500 and 10.55 lira become cents; 10.555, 1e9, -1, above the limit are refused | Lira are taken as cents (not tried) | 3 |
| `composer/flat_test.go:370` | Everyone only if said; with items or as an empty list refused | An empty list means everyone; everyone wins over items (both planted) | 10 |
| `composer/flat_test.go:383` | A problem deep in the tree carries the id of the LLM | The wrong item is named (not tried) | 5 |
| `composer/flat_test.go:408` | 64 lists at once, 200 times: no rule mixes with another | State is shared (not tried) | 4 |
| `composer/loop_test.go:76` | An invalid rule goes back with its error and is corrected | An invalid rule is accepted (planted) | 5 |
| `composer/loop_test.go:108` | Ends after 5 answers; the first valid rule is final | 6 steps (planted) | 5 |
| `composer/loop_test.go:138` | An answer without a call: told to call a tool | The hint is missing (not tried) | 5 |
| `composer/loop_test.go:149` | Two calls, a sending tool, unreadable input: none is run | The first of two calls is run (planted) | 1, 2 |
| `composer/loop_test.go:189` | A question or a reason ends the loop, without a rule | An invalid rule is accepted (planted) | 5 |
| `composer/loop_test.go:268` | Exactly three tools, the schema lists every field and operator | A fourth tool is offered (planted) | 2 |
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
| `db/campaigns_test.go:212`, `db/role_test.go:76` | The app cannot change a brief or delete a campaign | The app may change a brief, or delete a campaign (both planted) | rights |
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
| `composer/text_test.go:21`, `:60`, `:78`, `httpapi/text_test.go:12`, `:28` | NUL, broken UTF-8 or more than 1,000 characters in a question or a reason goes back to the LLM; if it never corrects it the campaign fails and can be tried again; 1,000 are shown whole | Red run; NUL is let through (planted) | 40 |
| `mockllm/timeless_test.go:41`, `:49`, `:71`, `httpapi/briefs_test.go:20`, `:50` | 9 cart and purchase conditions without a time, alone and beside others: never a rule. A total without a time says "Tüm zamanlarda" | A time is borrowed or made up (planted by the subagent) | 41 |
| `httpapi/briefs_test.go:68` | 48 briefs inside the LLM at the same time keep their own conditions | A shared buffer, a result under the wrong campaign (planted by the subagent) | 42 |
| `web CampaignView.test.ts:321`, `:331` | HTML in a question, a reason or a condition is shown as text | `v-html` (planted by the subagent) | 43 |
| `httpapi/unstored_test.go:93`, `:107` | The database refuses or blocks the write of a result: the app goes on, nothing is half stored, trying again works | Panic; no time limit (planted by the subagent) | 44 |
| `cmd/api/kill_test.go:51` | SIGKILL during a preparation: the brief is kept, trying again works after the attempt | Startup ends running attempts (planted by the subagent) | 45 |
| `httpapi/key_test.go:62`, `:168`, `cmd/api/key_test.go:16` | The same request again, in all 7 states: 200, the first campaign unchanged, the LLM asked once | Red run; answered with 201, not prepared the first time (planted) | 46 |
| `httpapi/key_test.go:83` | The same request 20 times at once, with one or two briefs: one campaign, one attempt | Red run (20 campaigns); look first and write later (planted by the subagent) | 46 |
| `httpapi/key_test.go:206`, `:226`, `:241`, `:270` | The key with another brief 409; another or no key a new campaign; 14 bad keys 400; a refused brief leaves its key free | The brief is not compared, a bad key is ignored (planted) | 46 |
| `db/request_key_test.go:26`, `:65` | Unique in the database, the app cannot change it; old campaigns stay on the upgrade | Red run; the app may change the key (planted) | 46 |
| `web StartView.test.ts:165`-`:227` | The page keeps the key for the same text after an error; changed text or a success gives a new one | Red run; key dropped after an error, kept for a changed text (planted) | 46 |
| `db/reference_today_test.go:12` | The reference counts nothing after today in the last N days, for all 7 fields | Red run with the old reference | 47 |
| `composer/invisible_test.go:46`, `:78`, `httpapi/invisible_test.go:12` | A question or a reason of invisible characters goes back; visible text that holds them is kept | Red run; only spaces count as invisible (planted) | 48 |
| `cmd/api/killed_stored_test.go:46` | Killed after the brief is stored, before its preparation: sent again it gives the first campaign, the LLM is not asked, trying again works | A repeat prepares again, the key is ignored (planted) | 49 |
| `cmd/api/lost_connection_test.go:112`, `:134`, `:221` | The connection is lost before the result arrives, after it is stored, and all at once: nothing half stored, nothing written twice, the app goes on | Panic on a failed write, no check of the state (planted by the subagent) | 50 |
| `cmd/api/lost_connection_test.go:166` | The late result of an old attempt does not replace the new one | The attempt is not compared: the brief for İzmir gets the conditions of Van (planted) | 50 |
| `web StartView.test.ts:268`-`:364` | After a failed send the list is read again, text and error stay, an older answer does not win; the key stays if the page cannot be changed | Red run; list not read, key per click (planted) | 51, 52 |
| `cmd/api/lost_answer_test.go:96`, `:141` | The answer to a stored brief or to "try again" is lost, cut or silent: one campaign, one attempt | The key is ignored, a claim while one runs, no time limit (planted by the subagent) | 52 |
| `web StartView.test.ts:413`-`:443` | Sent twice before the first answer: the same key | A new key per send (planted by the subagent) | 53 |
| `httpapi/sql_text_test.go:72`, `:84`, `:102` | SQL in a brief, a question or a reason stays text; as a city it is refused | Text joined into the SQL, cities not checked (planted by the subagent) | 54 |
| `httpapi/counts_test.go:40` | 400 reads of the numbers of 5 campaigns by 10 readers while campaigns change: each its own | Shared rule, stored numbers (planted by the subagent) | 55 |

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

Closing review (2026-12-27), rows 40-48:

- **Subagent (Sonnet 5.6):** rows 40-48 test first, and five paths to a second campaign outside the rows.
- **Main session:** read the diff; ran the tests of `940f1c1`, `8416018`, `f2523b1` and `e1ac683` before their code, and row 47 with the old reference: all fail for the expected reason. Planted 16 faults, 15 caught. The one that was not is no fault: `unanswered = undefined` in `StartView.vue` changes nothing, because the page is built anew when it is opened again. `make test` and `make test-mutation`: exit 0.
- **Rows 49-55:** added after the user rejected three proposed limits, and after the rule that a gap on the way to a critical outcome is tested. All but 51 passed on the code as it was. The main session read the tests, ran `6fb0acf` before its code and planted the late result, the missing read of the list, the key per click and the repeat that prepares again: all caught. `make test` with the race detector and `make test-mutation`: exit 0 on `efa390d`.
- **Tried with the real process:** a volume with a campaign of `main` was upgraded and kept it; one key sent 10 times at once gave one campaign.

**Cases the AI proposed to accept without a test (2026-12-27):** The AI listed five untested cases and proposed to accept four as known limits: wordings the mock does not know, a kill before the preparation starts, a lost connection during the write, plain http. For data races it had written "caught only by chance" and ran the race detector only after the user asked for a list of what is really not tested. The user accepted plain http only. They want a solution for the mock, because no API key is handed over and the evaluators will most probably try the project with it; tests for the kill and the lost connection (rows 49, 50); and the races settled in ticket 10 for certain, because a message to the wrong people, or one brief with the conditions of another, is a very big problem. They also asked whether the AI gives too little weight to what matters, since these tests came only after they asked.

## Handoff

- **For 05, the first ticket under the new rules:** branch `ticket/05` from `main`, look from outside (done once on 2026-12-27, its paths are criteria in 05), one screen with the most serious paths, design note, scope, two subagents, planted faults, blind check. The agent that writes the tests sees no code, so the design has to give the signatures.
- **To reuse:** `CreateCampaignOnce` and `internal/httpapi/key_test.go` show how a repeated request is made harmless and how 20 requests are held until they overlap. `cmd/api/proxy_test.go` cuts or silences the connection to the database at a chosen statement; made for the approval, whose answer can be lost too.
- **The mutation list** does not contain the request key, the attempts or the texts of the LLM; they were tried with planted faults only.
- **Blind check, how it worked:** a folder outside the repository with the ticket (without its review record), `DECISIONS.md`, `GLOSSARY.md`, the output of `go doc -all` and a script that copies the tests into a hidden clone without the existing tests and runs them. The faults that had gone uncaught are not told to the agent.
- **Copies for trials:** `git clone` into the scratchpad and `docker compose -p <own name>`; zsh does not split a variable that holds a command, so such scripts run with `bash`.
- **Time:** about 1 h of spare time is left in the plan. If 05 and 09 are not done by Monday evening, 13 is made smaller first.
- **Versions waiting for their 7 days:** `vue-router` 5.7.7 from 2026-12-31, `pgx` 5.14.1 from 2027-01-02.
