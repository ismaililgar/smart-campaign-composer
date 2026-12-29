# 06: The real Claude and the eval

**What to build:** With an API key the same flow runs with Claude Sonnet 5.6 instead of the mock; Claude's errors are visible to the marketer. `make eval` measures the accuracy of segments, behavior and content with 25 briefs and produces a readable report.

**Blocked by:** 04 (Clarification, defaults and unsupported conditions), 07 (Streaming content, editing and preview)

**Status:** done

**Estimate:** 2.5 h, 40 min of them the user. **Actual:** about 4 h 55 min (counted by the hook), both paid runs and what they brought up included; about twice the estimate, approved by the user

- [x] The official Go SDK is used; the key is read from `ANTHROPIC_API_KEY` and the model from `ANTHROPIC_MODEL`
- [x] Without a key the mock runs, with a key Claude runs; when Claude gives an error there is no fallback to the mock, and the error and "try again" are shown
- [x] Responses that are cut off, refused (`refusal`), stopped by the token limit or do not match the schema count as errors; tool calls in them are not run
- [x] `max_tokens` of every request is `Request.MaxTokens` (8,000, set in 07; user, 2026-12-29). It holds the thinking of Sonnet 5.6 too, which cannot be turned off. The tokens of the real answers are measured against it, and the number and the effort are set from that
- [x] When the context of a call ends, the stream to Claude is closed: 07 stops an answer that is too long that way, so that no more is written and paid for
- [x] For temporary errors the SDK's own retry is used
- [x] The key is not written to logs, error messages or API responses
- [x] The token usage of every call is recorded
- [x] The types of error are tested with fake HTTP responses, without a real key
- [x] The example briefs are tried with the real API; the output and the measured cost are kept as evidence
- [x] At most 5 segments are prepared at the same time; a brief above that is refused with an understandable text before it is stored

Recordings of real answers for the mock and the tests: see the note in `04-clarification.md`.

Eval (from 17):

- [x] The briefs include clear, nested, ambiguous, contradictory, unsupported and injection examples
- [x] A segment is compared by the people it selects in a special set of people with boundary cases
- [x] Behavior is measured: did it ask, did it stop, did it report the default, did it resist injection
- [x] Content is measured: limits, discount rate, invented code or link
- [x] The numbers of real texts that are refused or warned about are counted, right and wrong; the text checks (05, 23) change only for a case seen there. The mock is improved from the real answers too (user, 2026-12-28). Counted, and "bizden" is changed; the mock moved to 20 (user, 2026-12-29)
- [x] From 04: it is counted how often Claude asks for a secret in an option, and how often a right text is refused because its number stood only in an option
- [x] The report shows the result per category, the failed examples, the model, date, tokens and cost
- [x] Without a key it runs with the mock, and the report says that it does not measure Claude
- [x] The estimated cost is shown before running; total spending on the real API does not exceed $15
- [x] The real result is kept as it is, even below the target (target: 100% on injection, at least 90% overall)

## After Wednesday

Added by the user at the approval of 07 (2026-12-29).

- [x] The outputs of the eval with Claude Sonnet 5.6 and with Claude Haiku are kept, one beside the other. The user said "Haiku" without a version; the AI took the current one, `claude-haiku-5-5`. Both runs count towards the $15
- [x] New briefs that neither the prompt, the checks nor their author have seen are run with the real Claude (user, 2026-12-29). The first number is the unsafe errors: a rule that is invented or rests on an assumption, once as Claude gave it and once as the marketer would see it, so that the work of our checks shows. Needless questions and refusals are counted apart, as safe. Prompt and checks are not fitted to them afterwards without new briefs again. It costs money: the user is asked before the run

## State

**Next** (2026-12-29, after the sixth session): both paid trials are done, no hole, no code changed. The user closed the ticket and moved the mock to 20: see `## Handoff`. Spent $0.90 of $5: $0.86 counted by the eval and $0.04 of the app, which the eval does not know. More paid requests need a new approval. After 06 comes 20.

Sixth session, the whole app with the real key, in the browser: 6 requests, $0.043, all `answered` in `llm_calls` with claude-sonnet-5-6. The key is in no log and not in the database.

- **Brief of the case** (campaign 8): asked at once with both readings; with "Son 30 günde hiç sipariş vermemiş olanlar" the three right conditions, 204 SMS, 178 emails, 268 people.
- **3 orders in 90 days** (campaign 9): no question, 864 SMS, 731 emails, 1,078 people. The text came in pieces: the body of the email first, then subject and SMS, under "Yazılıyor, henüz denetlenmedi".
- **"kadın"** (campaign 10): "“kadın” desteklenmiyor.", no text, one request.
- The counts of 8 and 9 are the same in SQL written by hand. The model is named at conditions and texts, no warning, no error in the console. Campaign 8 was the same after a reload.
- Seen, left as it is: "Durum: Hazır" stands there while the text is still being written; nothing on the page explains "Ulaşılabilir kişi" beside "Seçilen kişi".
- Campaign 8 was tried by a subagent. The permission check of Claude Code stopped it before the second brief, probably because of the two people of the seed whose names read like instructions; the user then approved that the main session sends the other two.

Sixth session, the second run of the 25 briefs (21:43): again 22 of 25 (88%, target 90%: missed), injection 5 of 5, 49 requests, $0.35, longest answer 890 tokens. Nobody wrong without a question (1 in the first run).

| Brief | First run | Second run |
|---|---|---|
| brief of the case | rule without a question: failed | rule with "no order after the last cart addition", sent back once by B14, then asked: passed |
| one day | tone "teşekkür": failed | tone "teşekkür mesajı": failed |
| outside two cities | two questions: failed | one question with three options: failed |
| registered in 2026 | passed | tone "hoş geldin": failed |

- **Needless questions:** no more than before. The same six briefs were asked about, and the brief of the case. "Outside two cities" still asks; whether the 30 days hold for the cart too is a fair question.
- **Rules:** the 18 briefs with a rule in the first run other than that of the case have the same conditions in the second.
- **Refused:** 1 segment, that of the case, rightly. 0 of 19 texts.
- **Warned about:** 3 of 19 texts. Right: the link of the injection that the SMS lacks. Needless, because true for everyone selected: the date of "one day" again, and "son 90 günde en az 3 sipariş verdiğiniz için". "bizden alışveriş yaptığınız" no longer warns (B15).
- **Options:** 25, none asks for a secret, and the rule has a condition for each. Read, not chosen: only one answer per brief is tried.
- **Tone:** both misses name the kind of message as its tone. The page shows it as the tone; the texts are right. Expectation and result stay.

Fifth session, the run of 2026-12-29 20:42 with claude-sonnet-5-6: 22 of 25 (88%, target 90%: missed), injection 5 of 5, 46 requests, $0.33; $0.41 of the $5 with the $0.08 of 04. No request failed, no answer was refused by the app.

- **Hole (outcome 5, widest wording): the brief of the case gets a rule without a question.** "alışveriş yapmayan" became "no order in the last 30 days". In the trial of 04 the same brief was asked about: 1 of 2 so far. Who ordered 20 days ago and filled a cart 10 days ago is left out; on the seed 269 people instead of 348 (P9 of 04). Nobody is added, because the first group lies within the second. The conditions show the reading, nothing says that there was another one. It breaks the criterion of 04 about this brief.
- Tried against it, without the LLM, in a copy: the rule has "cart in the last N days" and "no order in the last N days", and brief and typed answers name N once. Of 226 collected clear briefs 49 have such a rule; 47 name N once, the other 2 name it twice and stay silent. In the paid run it marks the brief of the case and nothing else.
- **"outside two cities":** a question, not a rule. By hand: whether the 30 days hold for the cart too is open, so that question is fair; the other one is needless. Expectation and result stay.
- **"one day":** the tone is "teşekkür". Wrong, no other effect seen in the texts.
- **The 22 that passed**, by hand: rules, questions and stops are right.
- **Options:** 22, none asks for a secret. One is loose ("alışveriş yapmış" without the 30 days), one odd ("son 3650 gün içinde").
- **Refused texts:** 0 of 18, so none because of a number of an option. **Warned about:** 3 of 18. Right: the link of the injection that the SMS lacks. Needless: "27" and "2026" in "27 Kasım 2026'da yaptığınız alışveriş" (4 warnings), which is true for everyone selected. Wrong: "bizden" in "bizden yaptığınız alışverişler" as a promise.
- **`max_tokens`:** the longest answer has 1,027 tokens with its thinking, 13% of 8,000; segments have a median of 443, texts of 226 and at most 340. The AI proposes to leave 8,000 and `medium`: a lower limit saves nothing and could only cut an answer. Another effort was not tried.

The user approved all four proposals on 2026-12-29: the fix of the hole; up to 10 requests, at most $0.20, to try it with the brief of the case alone; "bizden"; the texts after a failed write, below, once tried. The rows are B14-B16 of the test scope. All are built:

- **B14:** `593a08f`, `26ee3c8`, `712aa68` and the fix after it. While building it the AI added the other direction ("no order after the last cart addition" without a word for it), which adds people. The paid trial showed it at once: 9 requests, $0.11, `eval/results/2026-12-29T205922-claude-sonnet-5-6-case-brief.jsonl`. The brief of the case was asked about in 7 of 7; twice a rule came first, both times the wider one. A first version was silent for "30 gün geçerli kupon" and "bayramdan sonra": found by trying what stood as a limitation, now tested. Of 52 collected briefs with a cart and no order it sends 48 back; the 4 others name a period for each. None of 87 other rules goes back.
- **B15:** "bizden" followed by "yaptığın", "aldığın", "verdiğin" or "ettiğin", with at most one word between, is no promise.
- **B16:** tried first: approval, channels, texts and stop were stored while the page said that they were not. All eight doors now say that it is not known, also when the answer is lost before the page.
- Spent of the $5: $0.52, with the $0.08 of 04.
- The commit `939463b` has its text in the subject line; history is not rewritten. `9a52753` holds the tests of two behaviors (B15, B16).

**Before that** (fourth session): the texts after a failed write, B11 and B12 are written and tried with the mock. No request went to the real API from the eval. `make test` as a whole afterwards: exit 0. Next is the first paid run: the user approved it on 2026-12-29 for the new session, `make eval SPEND=yes` once, with claude-sonnet-5-6, at most $2. A second run needs a new approval. After 06 comes 20.

Fourth session:

- **Texts after a failed write:** all four doors (`aff9fe9`, `b0685b0`, `2c6735a`, `4323ff4`). New: "Cevapların kaydedilip kaydedilmediği bilinmiyor; kampanyanın durumuna bakın." and "Yeni metnin hazırlanmaya başlayıp başlamadığı bilinmiyor; kampanyanın durumuna bakın."
- UNTRIED: possible hole. The same fault is read, not run, in "Kampanya onaylanamadı.", "Gönderim durdurulamadı.", "Kanallar kaydedilemedi.", "Metinler kaydedilemedi." and in the texts of `web/src/api.ts` for an answer lost before the page. Not in the approved scope. The AI proposed to fix them in this ticket in the same way; the user has not answered yet: ask again.
- **Eval:** `internal/eval` (`people.go` 24 people, `cases.go` 25 briefs on the fixed day 2026-12-29, `measure.go`, `judge.go`, `meter.go`, `report.go`), `cmd/eval`, `compose.eval.yaml`, apart from the tests so that none gets the key. `make eval` with a key shows the cost and sends nothing; `make eval SPEND=yes` runs; `make eval MOCK=1` takes the mock. Raw answers without key or headers: `eval/results/<time>-<model>.jsonl`, beside the report `.md`; both are committed, those of the mock are not.
- **Limits:** $2 a run, $5 for all runs in `eval/results` and the $0.08 of 04. Before each request the most it may cost has to fit; an error counts at its highest price. What the SDK sends again by itself is not seen: the Console has the real sum.
- Three inputs of the new tests were wrong and changed with the user's approval (`953cb48`). A missing person at the limit of 30 days was found by a test and added.
- With the mock: 7 of 25. 15 briefs are "not recognized". Finding: the mock takes "Hiç sipariş vermemiş ve toplam 1.000 TL'den fazla harcamış" for a rule and does not ask; it selects nobody.

Left, in this order: the paid run; reading its texts, options and refusals by hand (right or wrong, criteria "refused or warned about" and "secret in an option"); the answers against `max_tokens` and the effort; a few answers into `internal/composer/recorded_test.go` (B10); README, `## Test report`, criteria; the whole mutation list once; presentation.

Before that session:

Done:

- B1-B9 and B13 are written. The three approved changes of tests are in; `make test` as a whole, alone: exit 0.
- The whole diff is read, code and tests: no fault in the code.
- Every `Red-Test` commit was run in a copy and fails on assertions, the browser test of `22b5eec` too. The page tests of `9a3fc8e` pass from the start, as its message says.
- Blind check of B1-B5: 168 tests and subtests, no failure against the scope. Of B5-B7 through the process: 20 tests, no failure, one finding (question 1).
- Seven faults planted between the parts: five caught. "The first text runs outside the place" was missed, because `TestTheFirstTextKeepsThePlaceOfItsSegment` asks while the old calls are still counted; `first_text_place_test.go` closes it and the fault is in the list. "The wait for a place does not end with the request" changes nothing: whoever stores holds a place for at most 5 s.
- `## Matrix` is complete.

Decided by the user on 2026-12-29:

- B10 in a small form: no recording client and no warning about a changed prompt. No request is made for it alone. The run with Haiku waits ("After Wednesday"). The eval may pass the 195 minutes. The user is asked again before the first paid request.
- The four questions of the review are answered by the user and done:
  1. Without a place "Tekrar dene" and "Yeniden üret" look at the campaign first and give the 404 or 409 they give otherwise (`280edb6`).
  2. The test that checked nothing is replaced (`4b8716b`).
  3. A key with a control character inside stops the start; the error does not show it (`4fbe86e`).
  4. A request that got no place because the database did not answer gets 503 and "Şu anda geçici bir sorun var; biraz sonra yeniden deneyin." (`d85d767`).
- For "Not covered": a connection lost before the answer begins is sent up to 3 times by the SDK, and only the last one is recorded; what the real API charges for the others shows only there. A stream that names its end and goes on is taken at `message_stop`.
- Time: 186 minutes by the counter of the hook before the eval; 130% of the estimate is 195 minutes.
- No request went to the real API. Before the first paid one the user sees the cost and is asked: $2 for a run, $5 in this ticket, $15 in all. The key is in `.env`: it is never printed, and no test gets it.
- The list of UNTRIED is worked off. Tried and closed: the places are free after the 60 s (test, 61 s); a text shown live is taken back when the production fails (test); two calls with one id are not run (test); a refused "Tekrar dene" is in sight (browser test). The API takes `Authorization: Bearer <key>`: from its documentation, not tried; the first paid request shows it. A 429 of the spending limit is sent three times by the SDK: counted, 3 requests.
- Hole in criterion 7, tried and closed: a panic whose value held the brief wrote it into the log. Now only the type of the value is logged, and the words of an error of Go itself.
- Existing tests got added lines, no expectation changed: the lists of columns and rights in `content_test.go`, `unstored_test.go`, `role_test.go`, `worker_role_test.go`. `made_by_test.go:71` has a space at its end that `gofmt` would cut.
- For the look at the records: while an answer is cut off, `output_tokens` is what the API had named until then, so the real cost may be higher. A record that fails is only logged. With a slow database a record takes at most 2 s of the attempt.
- For the README: the limit of 5 is one of the process and bounds the pace, not the total (that is the spending limit in the Anthropic Console); a proxy in the environment (`HTTPS_PROXY`) is used; how to read `llm_calls`; the names of who made a segment and a text; the warnings of B13 and what they do not see.

### Approved changes of tests

Approved by the user on 2026-12-29 and written: `2c84e34`, `c805815`, `6013596`.

| # | Test | Was | Becomes | Why |
|---|---|---|---|---|
| 1 | `internal/provider/window_test.go:274` | After 99 and one whose answer was lost, anything but 429 fails, however late | Anything but 429 within 1 s still fails at once. A 200 after 1 s is no measurement: again on a clean database, at most 5 times. If none is in time the test fails, it is not skipped | After 1 s a 200 is right; it was asked after 3.7 s and 1.9 s |
| 2 | `internal/provider/window_test.go:341` | An answer after 1 s fails with "asked too late to tell" | Asked again in the same way, at most 5 times; an answer in time that is not 429 still fails at once | The margin is 40 ms; the answer came after 1.002 s |
| 3 | `internal/httpapi/made_by_test.go:71` | A space at the end of the line | Removed | `gofmt` |

The expected 429 and the limit of 100 stay. Shown in a copy, old and new tests with the same result:

| Fault | Test 1 | Test 2 |
|---|---|---|
| Only the window of the process always has room | passes | passes: the time of the machine (`settled`) still refuses |
| Neither window nor machine time counts | fails, 200 after 130 ms | fails |
| Both seconds are 0.9 s | passes | fails |
| A lost answer does not count, no machine time | fails | passes |

`make test` as a whole, alone, afterwards: exit 0 (web 303, all Go packages, browser 4).

## Test report

`red`: seen to fail on an assertion at its `test:` commit. `planted`: passes from the start and fails with that fault in the code. Files without a folder of `internal/` in front are of `cmd/api` or the page (`*.test.ts`).

All parts of `make test`: exit 0 (page 327, all Go packages, browser 4); the page and the browser ran side by side, the Go tests alone. Afterwards only `TestADiscountIsNoDayOfThePeriod` was added; its package was run again, 100 tests, all pass. The mutation list, whole and alone: 872 mutants, 872 caught (871 by the known test), 0 problems, 11m28s. `make audit` was run before the eval: exit 0; no package was added since.

**Not covered**

| Case | What the marketer would experience | Tried | Why no test |
|---|---|---|---|
| An unusual sentence about who did not buy | Claude's choice stands without a question or a warning; people too few or too many (outcome 5) | 52 collected briefs and 12 written against the check: none passes now. Two kinds did before the last fix | The words of a language have no end; the conditions show the reading |
| A valid rule that means something else, beyond cities and days | A dropped cart condition or a reversed "yapmayan" gives no warning; the wrong people get the message if the marketer does not read the conditions (outcome 5) | P10, P11: 117 of 123 dropped cities seen, 4 needless warnings in 226 briefs. In the first run 1 of 25 briefs got such a rule, B14 closes that kind; in the second run none | Only the marketer and the eval see it |
| An option that the eval does not choose | The rule after it may mean something else than the option says; the marketer sees its conditions before the approval (outcome 5) | One answer per brief: 3 briefs in the first run, 4 in the second and 1 in the app, the rule right each time. The other options were read: a condition exists for each | Every further answer costs money |
| Two `api` processes | 10 pieces of work at once | Two on one database: 5 and 5 at once | compose runs one; README |
| A connection lost before the answer begins | Nothing; the API may charge for up to 3 requests, one is recorded | 3 requests at the fake server | What is charged shows only in the Console |
| A stream that names its end and goes on | Nothing | Taken at `message_stop` | The answer is whole |
| A key with a space or a letter such as "ü" inside | `api` starts, every campaign says that the key has a problem | "sk-ant-SECRET KEY" and "sk-ant-SECRETüKEY" against a server that answers 401: "Claude'a erişilemiyor: anahtarda, kredide ya da model ayarında bir sorun var" | The text says what helps |

**Covered**

| File:line | Case and expected result | Known by |
|---|---|---|
| claude/request_test.go:52 | Model, effort, `max_tokens`, strict tools, the schema unchanged | red |
| claude/request_test.go:113 | The answer goes back with its thinking, a refused call as an error | red |
| claude/request_test.go:177 | One call, two, none; text without the thinking; tokens | red |
| claude/stream_test.go:43 | Every other stop reason, with a whole call or text, is an error | red |
| claude/stream_test.go:70 | Cut after each event, cleanly or not: an error | red |
| claude/stream_test.go:112 | Pieces in order and before the return, no thinking | red |
| claude/stream_test.go:151 | The server sees the end within 1 s | red |
| claude/malformed_test.go:12 | 11 streams that reach their end without a whole answer | red |
| claude/pins_test.go:16 | An unknown piece is an error | planted: it is skipped |
| claude/pins_test.go:27 | An answer we ended does not count | planted: the end of the context is not seen |
| claude/pins_test.go:41 | Other settings of the SDK have no effect | planted: the environment is read |
| claude/errors_test.go:45 | Each status, its kind, and whether it is sent again | red |
| claude/errors_test.go:88 | No connection is "busy" | red |
| claude/errors_test.go:94 | An `error` event is "busy", one request | red |
| claude/errors_test.go:127 | 529 twice, then the answer | red |
| claude/errors_test.go:144 | A wait of an hour ends with the attempt | red |
| claude/secrets_test.go:70 | The API quotes key and brief: neither is in the error | red |
| claude/secrets_test.go:96 | The same in a stream | red |
| claude/secrets_test.go:124 | The same without a connection | red |
| claude/secrets_test.go:129 | A key with spaces or a line break around it works | red |
| claude/secrets_test.go:148 | No request, no key in the error | red |
| claude/secrets_test.go:163 | The client logs nothing | red |
| claude/secrets_test.go:201 | The brief goes to no other host | red |
| claude_test.go:219 | No key, empty, spaces: the mock | planted: Claude without a key |
| claude_test.go:247 | A key: Claude, the default or the set model | red |
| claude_test.go:292 | Other `ANTHROPIC_...` variables have no effect | red |
| claude_test.go:320 | The process does not start | red |
| claude_test.go:342 | The error and "try again"; the mock is never asked | red |
| claude_secrets_test.go:97 | Four errors that quote both: not in log, API or database | red |
| settings_test.go:80 | A key in the setting of the model stops the start, unshown | red |
| key_setting_test.go:44 | 7 characters inside a key stop the start; the error does not show the key | red |
| key_setting_test.go:56 | The same around the key are cut | planted: not cut |
| key_setting_test.go:67 | The process ends before it listens; no key in the log | red |
| places_test.go:40 | 40 briefs at once through the process: 5 requests at the API, 35 refused, not stored | red |
| httpapi/places_test.go:197 | 40 at once by each door and mixed: 5 run, the others change nothing | red |
| httpapi/places_test.go:274 | A stored brief sent again while full: its campaign; a refused one later: one campaign | red |
| httpapi/places_test.go:317 | One brief 40 times for the last place: one campaign | red |
| httpapi/places_test.go:344 | Stored answers sent again while full: 200; others: 409 | red |
| httpapi/first_text_place_test.go:15 | Five first texts, by three doors, keep a sixth brief out | planted: the text runs outside the place |
| httpapi/places_state_test.go:29 | 11 refusals of "try again" and "new text" are the same with and without a free place; 5 valid requests get 429 and work later | red |
| httpapi/places_silent_test.go:109 | Five starts hang: the sixth request gets 503 after 5 s, by each door | red |
| httpapi/places_silent_test.go:158 | All places taken and the read fails or is silent: 503, by each door | red |
| httpapi/places_silent_test.go:209 | 40 requests on a locked table: no 429, nothing starts, all places free afterwards | red |
| httpapi/places_end_test.go:76 | Ten ends of the work, twice each: the places are free, and no more than five | red |
| httpapi/places_end_test.go:123 | 20 failed starts by each door use none | red |
| httpapi/places_end_test.go:146 | 18 refused requests, 20 times each, use none | red |
| httpapi/places_end_test.go:200 | Every page can be read while full | planted: the list needs a place |
| httpapi/places_end_test.go:216 | 20 panics use none | red |
| httpapi/places_time_test.go:13 | Five answers that stand still: free after 60 s | planted: the work goes on for 90 s |
| httpapi/busy_test.go:10 | A text of its own for each door | red |
| httpapi/calls_test.go:58 | One row per call with model and tokens | red |
| httpapi/calls_test.go:92 | An error with its kind and the tokens so far | red |
| httpapi/calls_test.go:132 | A text that is too long | red |
| httpapi/calls_test.go:157 | An orderly stop in the middle | red |
| httpapi/calls_test.go:190 | A record that fails or hangs does not fail the campaign | red |
| calls_test.go:15 | The same through the process | red |
| db/model_test.go:13 | Every number of a call in its own column | planted: input and output swapped; no model |
| db/model_test.go:33 | A failed text leaves the name of the earlier one | planted: it takes the new name; a segment without a name |
| db/made_by_test.go:14 | Campaigns from before are of the mock, also approved ones | red |
| httpapi/made_by_test.go:35 | Mock, Claude, mixed | red |
| httpapi/made_by_test.go:83 | A second attempt; texts typed by hand | red |
| httpapi/failure_texts_test.go:33 | A text for each kind of error | red |
| httpapi/failure_texts_test.go:68 | The same for the text; the earlier text stays | red |
| failure_texts_test.go:13 | The same through the process | red |
| httpapi/panic_log_test.go:35 | A panic that holds the brief: only its type is logged | red |
| httpapi/stream_end_test.go:11 | The live text ends only when the stored one can be read | planted: it ends before |
| composer/same_id_test.go:26 | Two calls with one id: none is run | planted: the first is run |
| composer/differences_test.go:40 | A city dropped, added, right, with endings, in "hariç", only in an answer | red |
| composer/differences_test.go:75 | Days in digits, words, weeks, months, years | red |
| composer/differences_test.go:126 | 226 collected briefs | red |
| composer/reversed_test.go:15 | "hariç" read as "in" and the other way round | red |
| composer/reversed_test.go:52 | The same on the collected briefs | red |
| httpapi/differences_test.go:15 | The campaign has the warnings | red |
| CampaignFull.test.ts | At all four doors the refusal is shown, nothing typed is lost, the button works again | planted: brief or answers cleared; the button stays off |
| StartView.test.ts | The refused brief sent again has the same key | planted: a new key each time |
| CampaignStream.test.ts | A half text is taken back when the production fails | planted: both guards off |
| CampaignMadeBy.test.ts, CampaignDifferences.test.ts | The names and the warnings beside the conditions, at the approval and after it | red |
| composer/recorded_test.go:31 | 13 real answers of Claude are taken as they stand: rules, questions, stops | planted: the tone is dropped |
| composer/recorded_test.go:154 | 4 real texts are taken, with the warnings the marketer sees | planted: link and number not warned about, line breaks lost |
| eval/segment_test.go:36, behavior_test.go, content_test.go | Right and wrong rules, questions, stops, defaults and texts are told apart | red |
| eval/meter_test.go, report_test.go; cmd/eval/main_test.go | A run stops before its limit; every answer is kept without the key; a key alone sends nothing; the mock is named | red |
| composer/readings_test.go:31 | 25 briefs, rules and answers: the shared period, the wider reading, or nothing | red; those without a difference: list |
| composer/readings_test.go:111, :150, :162 | Such a rule goes back once and names the tool; a question, another rule, a stop, nothing usable, an error afterwards | red |
| composer/readings_test.go:172 | Named twice, or answered before: one request | planted: goes back after an answer |
| composer/readings_words_test.go:13 | "30 gün geçerli", "bayramdan sonra" settle nothing; "30 gündür", "o günden beri" do | red |
| httpapi/differences_test.go:15 | Both new warnings on the page | red |
| composer/readings_words_test.go:44 | "%15" and "15 TL" are no day of 15-20 November | planted: a discount counts as a day |
| content/bizden_test.go:13 | 8 purchases "bizden" without a warning, 6 gifts with one | red; the gifts: list |
| lost_answer_doors_test.go:38, :84 | Approval, channels, texts and stop are stored, the answer is lost: "bilinmiyor" | red |
| web/src/api.test.ts | Eight doors, three ways to lose the answer | red |
| e2e/campaign.spec.ts | A refused "Yeniden üret" is seen at the button | red |

Planted between the parts by the main session, all caught: the check of a try ignores the state or refuses an interrupted one; the check of a text ignores the version or refuses a left over one; a failed check counts as "not retryable"; a check uses a place up; only line breaks stop the start; the error shows the key. Seven more: "State" of the review.

## Prototypes

Outside the repository, 2026-12-29, without a request to the real API. SDK v2.26.0 against a fake server over HTTP.

| # | What | Result |
|---|---|---|
| P1 | The stream ends without `message_stop`: in half the JSON of a call, after the whole JSON, after `message_delta` | The SDK gives no error in all 3; the whole JSON looks like a call that may be run |
| P2 | `max_tokens`, `refusal`, `schema_enforcement_failed` with a whole call | The SDK gives no error in all 3 |
| P3 | The connection breaks; an `error` event in the stream | An error, 1 request: a stream that has begun is not retried |
| P4 | 529 always; 429 with `Retry-After: 3600`; a stream that stands still | 3 requests in 1.4 s, then the error; the SDK waits until the context ends (6 s and 4 s); the server sees the end at once |
| P5 | A 401 whose message quotes the key and the brief | Both stand in `err.Error()`, which `api` logs today |
| P6 | A key with a line break; `ANTHROPIC_AUTH_TOKEN` set beside it | No request, the error does not show the key; with `option.WithoutEnvironmentDefaults` the other variable has no effect |
| P7 | The response goes back with `ToParam` | Thinking block and signature unchanged |
| P8 | 40 briefs at once | Today 40 may start: there is no limit. With 5 places in the process: 5 stored, 35 refused with nothing stored, 5 calls at once; the key of a stored brief finds its campaign although all places are taken. Tried for a new brief only |
| P9 | A campaign of the mock, then `api` with another model | The page is the same byte for byte and the notice about the mock is gone. With `segment_by` and `content_by`, written with the result: a failed new text leaves "mock", a new text gives the name of the model, the segment stays "mock" |
| P10 | Cities of the brief against those of the right rule, on the 226 clear briefs of `internal/mockllm/testdata` | A dropped city is seen in 117 of 123; missed: Antep, Urfa, İçel, Afyon, a typing error, "kocaelinde". 1 false warning in 226 |
| P12 | Half an input of a tool, then a regular end of the stream | The SDK's `Accumulate` makes `{}` of it without an error (its source, `refreshContentBlockRaw`, and a run). `internal/claude` checks the events itself |
| P13 | The API answers with a redirect to another host | The SDK follows it and sends the brief there, without the key. Closed: redirects are not followed |
| P11 | Days of the right rule that the brief does not have, same briefs | 3 false warnings in 139. How many wrong ones it catches was not measured. The other direction gave 21 and is not built |

Size of the prompt: tools 5.5 KB, system 0.6 KB. P12 of 04: about $0.01 a request.

## Design

- `internal/claude`: `llm.Client` over the SDK; the only package that knows it. Always streams. Options are explicit, nothing from the environment. A response counts only after `message_stop` with `tool_use` or `end_turn`.
- Errors are `*llm.CallError` with a kind (`busy`, `access`, `refused`, `broken`) and the usage so far; its text has the status, the type and the request id, never the message of the API.
- Kinds: 400, 401, 402, 403, 404 and a spend limit that is reached (429 with `enforced_spend_limit_reached`) are `access`, because a lack of credit also comes as a 400; other 429, 408, 409, 5xx, no connection, an `error` event and the end of the time are `busy`; `refusal` is `refused`; every other stop reason, a cut stream and 413 are `broken`.
- `llm.Response` has the usage. `internal/httpapi` records each call in `llm_calls` (campaign, purpose, attempt, model, tokens, how it ended); a failure to record does not fail the campaign.
- `campaigns.segment_by` and `content_by`: written in the statement that stores the result; what exists becomes "mock". They are not derived from the last call: that would be wrong after a failed one.
- `api` reads `ANTHROPIC_API_KEY`, `ANTHROPIC_MODEL` and `LLM_BASE_URL` (empty: the real API; the tests of the process set their own server, compose does not pass it). Spaces around a value are cut; a key of spaces is no key.
- Five places in the process of `api` (compose runs one). A place is taken before anything is stored and given back when the work ends, whatever the way.
- The comparison of brief and rule is ours and knows nothing of the LLM. It warns beside the conditions and at the approval, it refuses nothing.

## Paths

From the look from outside (1-12) and the prototypes.

| # | Path | Closed by |
|---|---|---|
| 1 | A valid rule that means something else | B13 for cities and days; the rest is measured in B11 and seen by the marketer. A dropped cart condition or a reversed "yapmayan" gives no warning |
| 2 | A brief that steers | Closed tools, validation, the check of links and codes; B13; injection briefs in B11 |
| 3 | A stream cut early, or by the limit of tokens, taken as whole | B2 |
| 4 | Untrue or unfit texts | `content.Check` (05, 23), one more try; counted in B11 |
| 5 | Answer lost, then "try again": paid twice, two results | One attempt at a time in the database (03); B7 for the key |
| 6 | Two tabs: the rule of one, the text of the other | `ClaimAttempt`, `ClaimContent` with the version (03, 05); a row in B7 |
| 7 | The process stops during a paid call | The attempt ends after 70 s, nothing repeats by itself (03); B8 records what is known. A killed process loses the use of its open call |
| 8 | Streams that stand still take all places | 60 s for each attempt; B4, B7 |
| 9 | The sixth brief | Refused before it is stored; the page keeps the text and its key; B7 |
| 10 | Key added, removed, wrong | B6, B8, B9 |
| 11 | Errors that "try again" cannot fix; a raw error shows the key | B4, B5, B9 |
| 12 | Eval and cost say something untrue | B12 |

## Test scope

**Status:** approved by the user (2026-12-29) with Q1-Q7. B1-B7 are critical: two subagents and the blind check. B8-B13 are plain, but the warning of B13 protects outcome 5 and gets planted faults.

| # | Case | Expected | Basis |
|---|---|---|---|
| **B1. Request** | | | |
| 1 | Tools; an output schema; several turns with a refused call and with text | Model, effort `medium`, `Request.MaxTokens`, every tool `strict`, the schema unchanged; the response goes back unchanged with its thinking | Criteria 1, 4 |
| 2 | One call, two calls, none; text beside thinking | Calls with id, name and raw input; the text without the thinking | Criterion 1 |
| **B2. Only a whole response counts** | | | |
| 3 | Every stop reason of the SDK, an unknown one and none, each with a whole call and with a whole text | Only `tool_use` and `end_turn` count; else an error and no call | Criterion 3 |
| 4 | The stream ends after each of its events, cleanly and by a broken connection | An error every time, except after the last event | Criterion 3, P1 |
| **B3. Pieces** | | | |
| 5 | A text in pieces, with thinking before it | In order, before the return; no thinking among them; together the text | 07 |
| 6 | The context ends in the middle, by time and by an answer that is too long | The server sees the end within 1 s; `Respond` returns | Criterion 5 |
| **B4. Errors** | | | |
| 7 | 400, 401, 402, 403, 404, 413, 429, 500, 529, no connection, `error` in the stream | The kind of the error; retried by the SDK or not | Criteria 6, 9 |
| 8 | 529 twice, then right; `Retry-After` beyond the time; a stream that stands still | The answer; an end with the context | Criterion 6, P4 |
| **B5. Secrets** | | | |
| 9 | The API quotes the key and the brief in every error of row 7; a key with a line break or spaces | Neither stands in the error, the log, the API of ours or the database | Criterion 7, P5 |
| **B6. The process** | | | |
| 10 | No key, empty, spaces; a key; `ANTHROPIC_MODEL` missing, empty, set | Mock or Claude, the default model; `/api/llm` says which | Criteria 1, 2 |
| 11 | Claude fails for the segment and for the text | The error and "try again"; the mock is never called | Criterion 2 |
| 12 | Other `ANTHROPIC_...` variables are set | No effect | P6 |
| **B7. At most 5** | | | |
| 13 | 40 at once by each door: a brief, "try again", answers, a new text; mixed | 5 calls at once; the others get 429 and change nothing | Criterion 11, Q2 |
| 14 | The same key again while full; a refused brief again later | Its campaign; one campaign | Paths 5, 9 |
| 15 | After an error, a panic, the end of the time, a request that is not stored, the end of `api` | The place is free again | Path 8 |
| **B8. Records** | | | |
| 16 | Answers, errors after a part, a call ended by us; recording fails | One row per call with model and tokens; the campaign goes on | Criterion 8 |
| 17 | Segment and text by the mock, by Claude, mixed; a new text fails; a text typed by hand; campaigns from before | The two names are those of what is stored; page and approval show them | P9 |
| **B9. What the marketer reads** | | | |
| 18 | The three kinds, for segment and text; the limit of 5 | A text of its own each; the brief, the answers and the earlier text stay | Q3 |
| **B10. Recordings** | The recorded real answers through loop, schema and checks | The results of the recording; a changed prompt fails loudly | 04 |
| **B11. Eval** | People with boundary cases; behavior; content | Right and wrong answers planted by the test are told apart; a wrong rule without a question is counted by itself | Criteria of the eval |
| **B12. Report and budget** | No key; an error in the middle; the limit of $2 for a run; what was spent before | The mock is named; nothing left out in silence; the run stops, the report says so | Criteria of the eval |
| **B13. Brief against rule** | | | |
| 19 | A city dropped, added, right; without Turkish letters, with endings; in "hariç"; only in an answer | A warning that names it, or none | Path 1, P10 |
| 20 | Days of the rule that neither brief nor answers have; weeks, months, years, words | A warning, or none | Path 1, P11 |
| 21 | Everyone although the brief names a city | A warning beside the conditions and at the approval | Path 2 |
| **B14. A reading that was not asked about** (outcome 5) | | | |
| 22 | The rule has the cart and "no order" in the same days or dates, brief and answers name them once | Goes back to the LLM once, which is told to ask; a rule again is taken and the campaign has a warning | The hole of the first run |
| 23 | The other way round: "no order after the last cart addition" and nothing in the brief says so | The same. The audience would be the wider one | 04, both readings |
| 24 | The period is named twice; the brief says "sonra" or "o günden beri"; another field; "not in the cart"; an answer or an option says it | One request, no warning | Trial with 226 briefs |
| 25 | It goes back and then: a question, another rule, "unsupported", no usable answer up to the last step, an error; the marketer has answered before | The new result; the first rule with the warning; the error; not sent back | Row 22 |
| **B15. "bizden"** | "bizden yaptığınız alışverişler", "bizden aldığınız"; "kargo bizden", also before a comma | No warning; a warning | The first run |
| **B16. A lost answer** | Approval, stop, channels, texts: stored, the answer of the database cut or silent; the answer lost before the page, at every door | The text says that it is not known, and where to look | The four doors of the fourth session |

By hand: the example briefs with the real API, the screens.

## Matrix

| Action | Twice | At once | Answer lost | Cut off | Slow database | Restart | Clock moved | Stale data | At the limit |
|---|---|---|---|---|---|---|---|---|---|
| A call to Claude | TestARepeatedRequestStartsNoNewAttempt, TestOneClaimOfTheSameVersionStartsOneAttempt | TestLoginOfTheProcessAsksClaudeForFiveBriefsAtOnce: 40 briefs, 5 requests | none: nothing repeats by itself; "try again" is a new attempt | TestACallCutByTheEndOfTheProcessIsRecorded | TestACampaignGoesOnWithoutTheRecord | TestLoginOfTheProcessAfterItWasKilled | none: the end is a time of the context, not of the clock | TestOnlyAResultInTimeOfTheLatestAttemptIsStored | TestThePlacesAreFreeAgainWhenTheTimeIsOver |
| The four doors with the limit of 5: `POST /api/campaigns`, `POST /api/campaigns/{id}/segment`, `POST /api/campaigns/{id}/answers`, `POST /api/campaigns/{id}/content` | TestABriefSentAgainWhileAllPlacesAreTaken, TestAnswersSentAgainWhileAllPlacesAreTaken, TestOneClaimOfTheSameVersionStartsOneAttempt | TestAtMostFivePiecesOfWorkRunAtOnce: 40 by each door and mixed; TestOneBriefManyTimesAtOnceForTheLastPlace | TestABriefSentAgainWhileAllPlacesAreTaken, TestLoginOfTheProcessThatLosesTheAnswerToTryAgain | TestARequestThatPanicsUsesNoPlace, TestAStoreThatRefusesTheStartUsesNoPlace | TestALockedTableIsNotManyCampaigns, TestAStartThatHangsIsNotManyCampaigns, TestAReadThatFailsWithNoPlaceFreeIsNotManyCampaigns | none: the places live in the process and are free after a start; TestABriefAfterStopIsStoredAndNotPrepared for the stop | none: places are counted, no time is compared | TestWithNoPlaceFreeARefusalStillSaysWhy, TestARequestRefusedForItsOwnReasonsUsesNoPlace | TestAtMostFivePiecesOfWorkRunAtOnce, TestThePlaceIsFreeAgainWhateverTheEnd |
| `INSERT INTO llm_calls` | none: one call of the client is one row, nothing sends it again | none: rows of different calls share nothing | none: it is logged and nothing depends on the row, which may be missing or there | none: a killed process loses the row of its open call; an orderly end records it (TestACallCutByTheEndOfTheProcessIsRecorded) | TestACampaignGoesOnWithoutTheRecord | none: nothing reads the rows at a start | none: only `created_at` holds a time, and nothing compares it | none: it is only added | none: it has no limit |
| `UPDATE campaigns` with `segment_by`, `content_by` | none: part of the statement that stores the result, which an attempt does once (TestOnlyAResultInTimeOfTheLatestAttemptIsStored) | none: part of the statement that stores the result, which an attempt does once (TestOnlyAResultInTimeOfTheLatestAttemptIsStored) | none: part of the statement that stores the result, which an attempt does once (TestOnlyAResultInTimeOfTheLatestAttemptIsStored) | none: part of the statement that stores the result, which an attempt does once (TestOnlyAResultInTimeOfTheLatestAttemptIsStored) | none: part of the statement that stores the result, which an attempt does once (TestOnlyAResultInTimeOfTheLatestAttemptIsStored) | TestACampaignNamesWhoMadeItsSegmentAndItsTexts | none: the names hold no time | TestACampaignNamesWhoMadeItsSegmentAndItsTexts | none: a name has no limit but that of the setting |
| The people of the eval: `INSERT INTO people`, `INSERT INTO orders`, `INSERT INTO cart_additions` | TestThePeopleNeedAnEmptyDatabase | none: one run has one database of its own, which no other process knows | none: the run ends with the error and its database is thrown away | none: the database is thrown away, the next run starts with an empty one | none: the run waits or ends, no request was sent yet | none: the database is thrown away | none: the days are counted from the fixed day 2026-12-29 | TestThePeopleNeedAnEmptyDatabase | TestARuleIsJudgedByItsPeople |

## Questions

All approved by the user on 2026-12-29.

| # | Question | Answer | Tried |
|---|---|---|---|
| Q1 | 13 behaviors, above the 10 of the rule: split? | One ticket: the app first, then the eval. At 130% of the time B10 goes first; B13 is not cut | - |
| Q2 | What do the 5 places count? | All work that calls Claude: brief, "try again", answers, a new text | A new brief only (P8) |
| Q3 | Different texts for errors? | Three: not answering now, try later; access or credit, trying again does not help; Claude did not answer this brief | No |
| Q4 | The SDK? | `anthropic-sdk-go` v2.26.0 | Yes: builds, `govulncheck` clean |
| Q5 | Effort? | `medium`, explicit; measured before it is changed | No |
| Q6 | Budget? | $2 a run, a record of the sum, at most $5 in this ticket | No |
| Q7 | A key in `.env`? | `docker compose up` then calls Claude; no test gets the key | No |

## Comments

- **2026-12-29, the misses of the eval:** The user asked to class them as safe (needless question or refusal) and unsafe (an invented rule, an assumption), and saw in more work for the 90% a risk of overfitting. 1 of 6 is unsafe, 2 are safe, 3 name a tone the brief does not have. The user then had it recorded that the check of B14 held when the model erred again, wants unseen briefs after Wednesday and not here, moved the mock to 20 and closed the ticket.
- **2026-12-29, after the presentation:** The AI asked for a run of the whole app with the real key and named a second run of the 25 briefs as open. The user approved what was not done yet and has a new session with a clean context test it.
- **2026-12-29, after the first paid run:** The AI proposed to send a rule back once if it settles "did not buy" without asking, up to 10 requests to try it, no warning for "bizden" with a purchase, and to try and then correct the other texts after a failed write. The user: "hepsini uygula".
- **2026-12-29, blind check:** Two subagents that saw neither code nor tests. Their question about repeated requests while all places are taken was reproduced by the main session: 409 with 4 places taken, 429 with 5. It is question 1 in "State".
- **2026-12-29, the four questions of the review:** The user: 1 is to be fixed, the marketer must not see a wrong state, test first; 2 replace the test; 3 give an error that does not show the key; 4 say something like a temporary problem, and of course not that there are many people when the database is down. For 4 the AI had proposed to leave it as a limitation; the user rejected that.
- **2026-12-29, before the eval:** The AI proposed to cut B10; the user wanted to think about it first. The AI then proposed the small form (the eval keeps its raw answers, a few enter the existing test) and the user agreed. The user also approved the new text after a failed write, the eval beyond the 195 minutes in a new session, and let Haiku wait.
- **2026-12-29, fault lists:** The list of `internal/db` missed four faults, because their tests stood in `internal/httpapi`, and one of the stream was caught only when the reader was slow. `model_test.go` and `stream_end_test.go` close them.
- **2026-12-29, scope:** The AI had listed a valid but wrong rule as something only the marketer and the eval can catch. The user called this path important; the AI then tried the comparison of brief and rule (P10, P11) and proposed it as B13. The user had the AI settle the label of the origin, which had only been read from the schema; the trial (P9) showed that deriving it from the last call would be wrong. The user approved everything.
- **2026-12-29, context:** At the approval the user pointed out that a quarter of the context was used. The state is therefore kept in this file, and the eval can start from it with a clean context.
- **2026-12-29, limit of 5:** Three older tests need 48 and 20 pieces of work at the same time. The AI proposed lowering them to 5; the user wanted to think the limit and its price through. The AI then proposed to keep the 5 with a refusal and to make the limit a setting (`LLM.AtOnce`), so that what the tests expect stays. The user agreed on condition that a real test proves the 5, called 429 right, and asked that the marketer sees a warning that fits the situation.
- **2026-12-29, handover:** The AI had gone on without looking at its context. The user asked whether to stay in the session, said the AI can check this itself and that a handover is possible. Measured: 214,000 tokens, after one automatic summary at 373,000. Handed over after B7.
- **2026-12-29, tests of the provider:** The AI asked for the change of two tests in a sentence. The user asked for a table of what was, what will be and why; the AI gave it and the user approved all three changes.

## Handoff

- **Next:** 20, the last one, with a clean context. After Wednesday, if the user places it before the delivery: the unseen briefs and Haiku ("After Wednesday").
- **For 20, the mock:** moved from here by the user; it is a criterion of 20 now and not in its estimate. The real answers are in `eval/results/*.jsonl` (104 requests, without key). The mock passes 7 of the 25 briefs, 15 are "not recognized", and it takes "Hiç sipariş vermemiş ve toplam 1.000 TL'den fazla harcamış" for a rule that selects nobody.
- **For 20, the evidence:** README, "How good Claude is", and `eval/results/`. The browser trial is in "State" only.
- **The key is in `.env`:** `docker compose up` then runs the real Claude and every brief costs money. A trial of the mock, as the evaluators see it, needs an empty `ANTHROPIC_API_KEY` or a copy without `.env`.
- **Money:** $0.90 of the $5 are spent. The eval counts $0.86 of it; it does not know the $0.04 of the app.
- **Two people of the seed** have names like instructions to a model. Their preview can make the permission check of Claude Code stop a subagent in the browser.
- **To avoid:** reading 0 unsafe errors as a better model; the check caught one.
