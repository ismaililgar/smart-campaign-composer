# 20: Delivery

**What to build:** Someone seeing the project for the first time installs it, tries it and learns its limits from the README alone.

**Blocked by:** every must have ticket (`DECISIONS.md`, "Scope and order until the delivery"); a ticket not done is written in the README

**Status:** done (user, 2027-01-01: to be closed and merged without asking again if both runs pass)

**Estimate:** 3 h, 70 min of them the user (was 2 h; the mock and the unseen briefs were added by the user, 2026-12-29); target Friday 2027-01-01 15:00, deadline 17:00. **Actual:** about 4 h 20 min, by the reminder of the hook

- [x] In a clean copy, `docker compose up` and `make test` work without `.env`; their output is verified
- [x] The README covers setup, a short architecture, the flows to try and the known limitations; it explains why the case's brief starts with a question
- [x] `make audit` is run again and the images are looked at once more by hand; the remaining findings are written in the README's known limitations (see `DECISIONS.md`, "`npm audit` findings" and "Third-party packages and images")
- [x] The README links to the evidence of the trial with the real Claude
- [x] The mock is improved from the real answers of Claude in `eval/results/` (moved from 06; user, 2026-12-29). Settled with the scope: A, B and C below
- [x] `README.md`, `DECISIONS.md`, `GLOSSARY.md`, the ADR, `CLAUDE.md` and `docs/agents/` are compared with the code; every command in them is run
- [x] Finished tickets are `done`; those not done are stated in the README
- [x] The skills in use really support the project; unused ones are removed
- [x] `ai-sessions/` contains the masked raw records of all sessions; every line is valid JSON
- [x] The repository and its history are scanned for keys, emails and personal data
- [x] New briefs that neither the prompt, the checks nor their author have seen are run with the real Claude, and the 25 briefs with Claude Haiku (moved from 06, "After Wednesday"). The user sees the cost before each paid run
- [x] `go.opentelemetry.io/otel` is at a version without GO-2026-6975

## Test scope

**Status:** approved by the user (2026-12-29).

| # | Case | Expected | Basis |
|---|---|---|---|
| **A. A contradiction gives no rule** | | | |
| 1 | "Hiç sipariş vermemiş" with a lower limit of spending, or with "son N günde alışveriş yapan"; also when "never" comes from an answer | No rule, the mock stops | The rule selected nobody |
| 2 | "Hiç sipariş vermemiş" alone, or with an upper limit of spending | The rule as today | Row 1 may not go too far |
| **B. Typed answers and a greeting are understood** | | | |
| 3 | "Son 30 günde sepetine ürün ekleyenler", "Son kez sepete ekledikten sonra sipariş vermemiş olanlar" as answers | A rule, the question does not come again | Answers of the eval |
| 4 | Such an answer with one more condition, or about something that was not asked | Asked again | An answer may not lose a condition |
| 5 | "Bütün müşterilere yeni yıl kutlaması gönder. Metinler Türkçe olsun."; "yeni yıl müşterileri" | Everyone; no rule | Brief of the eval |
| **C. The text follows tone and occasion** | | | |
| 6 | A close tone; none or a formal one | "sen"; "siz" | "Samimi" changed nothing |
| 7 | Cart, thanks, welcome, new year; people who did not add to the cart | A sentence for each; none about a cart | Texts of Claude in `eval/results/` |
| 8 | The longest name with codes and links of every length | At most 160 characters; the link counts more than the sentence | Limit of the case |
| **D. Found by the installation from the README** (approved by the user, 2026-12-31) | | | |
| 10 | The page reads after the segment is stored and before its text begins: after an answer, or opened just then | It reads again and shows the text; without a text it stops after one more read | README, "Works today" |
| **All** | | | |
| 9 | The 450 briefs of `mock-briefs/`, old and new mock (by hand) | The same decisions | No regression |

By hand: the installation from a clean copy, every command in the documents, the images, the records of the sessions.

## Test report

**Not covered**

| Case | What the marketer would experience | Tried |
|---|---|---|
| The page reads twice, a second apart, while the segment is stored and the text has not begun | "Hazır" without a text until the page is loaded again | In a copy: still stuck. Between the two is one write of the database, so it would have to take over a second |
| `make test` on a slow machine | An evaluator may see a failed test of times or speed | Two processors, the database on one: `internal/sending` fails, the other 16 packages pass. See `## Comments` |
| A contradiction of another kind, "son 7 günde alışveriş yapan ve son 30 günde hiç alışveriş yapmayan" | The mock stops too, but does not say what contradicts what | Eval: no rule |
| "Teşekkür" or "yeni yıl" in a brief that means something else by it | A needless friendly sentence, seen before the approval | Not looked for one by one; 450 briefs: every text passes the checks |

**Covered** (`internal/mockllm`; red run in a copy at each `test:` commit, and the planted faults)

| Case and result | Breaks with | Where |
|---|---|---|
| "Hiç sipariş vermemiş" beside a sum or a purchase, also from an answer: no rule | the contradiction is not looked at | `contradiction_test.go:16`, `:29` |
| The same beside an upper limit or alone: a rule | an upper limit counts as a contradiction | `contradiction_test.go:40` |
| "Son 30 günde sepetine ürün ekleyenler" as an answer: a rule; with "İzmir'de" or about others: asked again | an answer about other people is taken | `whole_answers_test.go:11`, `:40` |
| "Yeni yıl kutlaması" is a greeting; "yeni yıl müşterileri" gives no rule | every "yeni yıl" is a greeting | `whole_answers_test.go:59` |
| "Samimi": "sen"; "samimi ve resmi" or nothing: "siz" | the tone is not looked at | `tone_test.go:16` |
| A sentence for cart, thanks, welcome, new year; none for people without a cart | the cart condition is not looked at | `tone_test.go:39`, `:57` |
| A page that reads just before the text begins, after an answer or opened then, shows the text; without a text it stops after one more read | it reads again only after "preparing" | `web/src/views/CampaignContent.test.ts`, the last three |
| At most 160 characters; the sentence gives way to code and link | the length is not looked at | `tone_test.go:70`, `:104` |

`make test-mutation PKG=internal/mockllm`: 47 of 47. By hand: 450 briefs, the same decision in each. Eval of the mock: 10 of 25 (was 7), wrong people without a question 0 (was 1).

Whole list on 2027-01-01 (22 minutes): 968 of 968 caught. `TestWith1PercentOfTheConnectionsCutSendingKeepsItsSpeed` failed once in it without a fault; alone it passed 6 of 6 with 81 to 82 messages a second, and it wanted 80. It wants 60 since `085b267`; see `## Comments`.

## Comments

- **2026-12-29, scope.** Tried by the AI before the approval, in copies without `.env`: `docker compose up` ready in 17 s with a filled cache; the three parts of `make test` one by one pass; `make audit` passes. A prototype of A, B and C: 10 of 25 briefs instead of 7, wrong people without a question 0 instead of 1, no decision changed in 450 briefs.
- **User decided (2026-12-29):** A, B and C of the mock are built; dates, "ya da" and "çok harcayan" stay limitations. Unseen briefs and Haiku come before the delivery; the AI had proposed Haiku for after it. The holes under "After Wednesday" of 12 are solved too; the AI had proposed to leave the sending as it is. They get their own ticket, 24.
- **User decided (2026-12-29):** The email address in the authors of the commits may be seen. The repository becomes public on the last day. The records are copied with "kaydet" before the delivery, so no script for it. No AI tool besides Claude Code was used.
- **User steered (2026-12-29):** asked for attention to the new finding of `govulncheck` although our code does not call it. GO-2026-6975 is in `go.opentelemetry.io/otel` v1.33.0, which the SDK of Claude brings along; v1.47.0 (2026-10-02) fixes it. Tried in a copy: builds, no finding left.
- **User found an error (2026-12-29):** in the unseen brief 6 the expected tone was "hoş geldin". That is the kind of the message, not its tone, and the same mistake for which Claude lost a brief of the 25. The AI had read the 20 briefs and missed it. Corrected before any run, with two of the same kind the AI then found: 7 ("kış fırsatı") and 11 ("özledik sizi"). All three expect no tone now.
- **2026-12-31, found by the installation from the README alone** (subagent with a clean context, clone without `.env`): the flows work. `make test` failed there once: `TestAnOldHolderDoesNotFreeThePlaceOfAnother`, 8 slots, want 10. The helper `collect` waited 300 ms for all ten. On one processor 3 tests of the places failed in 3 runs, never with more than 10; with 300 ms after each slot none did. And a page that read between the segment and its text stayed at "Hazır" without the text: reproduced in a copy. **User approved (2026-12-31):** the fix of the page, and the change of `collect`.
- **User decided (2026-12-31):** nothing is changed for the two rules of Haiku; `DECISIONS.md`, "Model and mock LLM", says why Sonnet stays. The AI had proposed to send a cart without a period back once.
- **2026-12-31, the skills:** `setup-matt-pocock-skills` and `codebase-design` were never called in any session and are removed; `grill-with-docs` stays, because it only starts the two that were used.
- **2026-12-31, all Go tests on two processors, the database on one:** 16 of 17 packages pass, 8 tests of `internal/sending` fail, all because something took longer than the test allows; no message twice, no second above 100. Two of the 8 count the free places in 400 ms altogether, the same mistake as in `collect`. **User approved (2027-01-01):** `freePlaces` waits 400 ms after each place. The other six measure real waits and stay.
- **User steered (2027-01-01):** the reason for Sonnet in `DECISIONS.md` began with the number of briefs passed and read as if the better and cheaper model had been turned down. The user asked for a text that follows the real answers. Read side by side they showed errors of Haiku that the eval counts as passed, such as an invented condition of the discount. The AI had also given the price as a sixteenth, from a rounded number; it is about a fourteenth.
- **2027-01-01, a slow machine:** with the Go tests and the database on the same 4 cores all 17 packages pass. With 4 processors for the tests and one for the database `internal/provider` and `internal/sending` fail, because the database is the bottleneck. One of those failures names the limit: "right after 2 had been delivered: 100 accepted, want at most 98" (`shared_test.go:79`). It is no hole: the same test counts what became visible within one second, and that stayed at 100 or below; the burst took longer than a second. `make eval` with the key shows the cost and sends nothing; `scripts/set-api-key.sh` refuses a wrong key and writes a fake one, tried in the clone.
- 2027-01-01, `make test` in a clean clone of `26d7adc` without `.env`: exit 0 in 6 min 38 s.
- **User decided (2027-01-01), after the presentation:** in `TestWith1PercentOfTheConnectionsCutSendingKeepsItsSpeed` the upper bound, at most 100 in a second, is important and never changes. The lower bound of 80 is an expectation of the speed that depends on the machine: it may be relaxed or become another test, and which one was taken is written down with the reason. **The change of the test is approved.** The AI had proposed to leave the 80.
  - Proposal of the AI, not tried: 60 instead of 80. What the bound protects, that a repeat frees the place of its cut request, is checked by the same test without a clock (`lateNow` is 0). To be shown with the two faults that name this test in `caught.tsv`, "a repeat frees no place" and "a repeat is not seen".
- **User decided (2027-01-01):** the README also gets the time of `make test` and `make test-mutation`, an explanation of the 4 moderate findings of the audit, and the page that has to be loaded again as a known limitation. After that and with both runs passed the ticket may be closed and merged.
- **User decided (2027-01-01):** the screens get a design in a ticket of its own, 25: only the look, no feature added, removed or changed; the gap between segment and text may be closed there too. Beside it four reports without any change of the repository: requirements, delivery checklist, secrets, `ai-sessions/`.
- **2027-01-01, the lower bound of the speed** (`085b267`): relaxed from 80 to 60, not made another test. What it stood for, that a repeat frees the place of its cut request, is checked by the same test without a clock. Tried with both faults that name the test: 18 places late, want 0, each time, while the speed only fell to 78 to 80 from 82, so the old bound hardly told them apart. The wait for the end, 18 s, was a lower bound too (about 60 a second with the last retry) and is 25 s now. The unchanged code passed 3 of 3 with 82. At most 100 in a second is as it was.
- **2027-01-01, the last runs at `085b267`:** `make test` exit 0 in 6 min 29 s, 340 Vue tests, 17 Go packages, 4 browser tests. `make test-mutation`, the whole list: exit 0, 968 of 968 caught, 0 problems, 23 minutes. After them only `README.md` and this file changed.

- **2027-01-01, found by the report on the delivery:** the repository on GitHub is public already; this ticket had taken it for private. What was pushed on 2026-12-29, 22 session records with it, can be seen by everybody.
- **2027-01-01, the records and the scan:** all 45 main sessions and 118 subagents are in `ai-sessions/`; every line is valid JSON and has the type and id of its original. Masked in addition to before: shortened ids and the hash of the account, folders of other projects, the temporary folder of macOS, the addresses and names in the output of npm, a first name that stood alone (`1bf7530e`), names cut off in a path, text in the form of a key that is not in the code. A second script with patterns of its own found no name, address, user name, id or key of the user in the records, nor in the 1,936 other files of the history and the messages of 881 commits; what is left is test data. The 169 pictures were looked at by the AI.
  - Stays: the author of the commits (accepted by the user on 2026-12-29), and the first name in the version of `1bf7530e` that was pushed on 2026-12-29, because the history is not rewritten.
- **2027-01-01, the push was refused once:** GitHub took an invented Stripe key in a record (`ce87da8b` line 2441, a trial of the masking) for a real one. The commit was not rewritten; the user allowed the text on GitHub.
- **User steered (2027-01-01):** asked for a plan for the places where the delivery report looks weak, and approved it: the README is shortened (details now in `docs/features.md` and `docs/eval.md`, word for word), the narrow mock and the slow computer are named at its top, the five limitations that matter most stand first. The code stays as it is.

## Handoff

- **Next:** ticket 25, the design of the screens, on `ticket/25` from `main`; beside it four reports that change nothing in the repository, in `~/Developer/insider-reports/`. Then the last steps, in this order: "kaydet" after the session has ended, the scan of the new records, the push, the repository public (user). Target 15:00, deadline 17:00.
- **The last two criteria** were closed on 2027-01-01, see the last entry of `## Comments`.
- If 25 is not done at 14:00 it is not merged; `main` can be delivered as it is.
- The gap between segment and text is a known limitation in the README; 25 may close it and then removes it there.
- About $1.54 of the $15 for the API are spent; a paid run needs a new approval.
