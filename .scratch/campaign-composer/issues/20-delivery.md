# 20: Delivery

**What to build:** Someone seeing the project for the first time installs it, tries it and learns its limits from the README alone.

**Blocked by:** every must have ticket (`DECISIONS.md`, "Scope and order until the delivery"); a ticket not done is written in the README

**Status:** ready-for-agent

**Estimate:** 3 h, 70 min of them the user (was 2 h; the mock and the unseen briefs were added by the user, 2026-12-29); target Friday 2027-01-01 15:00, deadline 17:00. **Actual:** -

- [ ] In a clean copy, `docker compose up` and `make test` work without `.env`; their output is verified
- [ ] The README covers setup, a short architecture, the flows to try and the known limitations; it explains why the case's brief starts with a question
- [ ] `make audit` is run again and the images are looked at once more by hand; the remaining findings are written in the README's known limitations (see `DECISIONS.md`, "`npm audit` findings" and "Third-party packages and images")
- [ ] The README links to the evidence of the trial with the real Claude
- [x] The mock is improved from the real answers of Claude in `eval/results/` (moved from 06; user, 2026-12-29). Settled with the scope: A, B and C below
- [ ] `README.md`, `DECISIONS.md`, `GLOSSARY.md`, the ADR, `CLAUDE.md` and `docs/agents/` are compared with the code; every command in them is run
- [ ] Finished tickets are `done`; those not done are stated in the README
- [ ] The skills in use really support the project; unused ones are removed
- [ ] `ai-sessions/` contains the masked raw records of all sessions; every line is valid JSON
- [ ] The repository and its history are scanned for keys, emails and personal data
- [ ] New briefs that neither the prompt, the checks nor their author have seen are run with the real Claude, and the 25 briefs with Claude Haiku (moved from 06, "After Wednesday"). The user sees the cost before each paid run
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
| **All** | | | |
| 9 | The 450 briefs of `mock-briefs/`, old and new mock (by hand) | The same decisions | No regression |

By hand: the installation from a clean copy, every command in the documents, the images, the records of the sessions.

## State

2026-12-29, 22:25. On `ticket/20`, not pushed; `main` was pushed to the private repository at `505a663`.

- **Done:** the mock (A, B, C) and `otel`. `make test` as a whole passed at `c0b32d1`; after it one pinning test in `internal/mockllm` and the list of faults changed, and that package was run again with its 47 faults.
- **Next 1, the unseen briefs and Haiku:** `.scratch/campaign-composer/unseen-briefs.jsonl`, committed before any run; its author, a subagent, saw neither prompt nor code nor earlier briefs. The user has read the expected meanings. `make eval BRIEFS=unseen` is ready: 69 people on the boundaries, every brief told apart from wrong rules by tests; Haiku has its price ($0.10 and $0.50). No paid run was made yet. **The user approved three runs on 2026-12-29, about $1 at most together, each once:** Sonnet 5.6 with the unseen briefs, Haiku 5.5 with the unseen briefs, Haiku 5.5 with the 25. Any other paid run is asked for again. `make test` as a whole has not run since the eval changed. The first number is the unsafe errors, as Claude gave them and after our checks. Neither prompt nor checks are fitted to these briefs. The user is asked with the cost before each paid run; $0.90 of the $15 for the API are spent
- **Next 2:** ticket 24, a session of its own, critical.
- **Next 3, the rest of 20:** the other criteria. Found with the scope, not fixed yet: `internal/content` is missing in "Structure" of `CLAUDE.md`; the skill `setup-matt-pocock-skills` was never called; the README says of the clock jumps "will be solved together"; `docker compose up` without a build cache was not tried; the images were not looked at; the key-like texts in the history and in `ai-sessions/` look like examples and test data, each is still to be looked at. The whole mutation list runs once before the presentation.

## Test report

**Not covered**

| Case | What the marketer would experience | Tried |
|---|---|---|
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
| At most 160 characters; the sentence gives way to code and link | the length is not looked at | `tone_test.go:70`, `:104` |

`make test-mutation PKG=internal/mockllm`: 47 of 47. By hand: 450 briefs, the same decision in each. Eval of the mock: 10 of 25 (was 7), wrong people without a question 0 (was 1).

## Comments

- **2026-12-29, scope.** Tried by the AI before the approval, in copies without `.env`: `docker compose up` ready in 17 s with a filled cache; the three parts of `make test` one by one pass; `make audit` passes. A prototype of A, B and C: 10 of 25 briefs instead of 7, wrong people without a question 0 instead of 1, no decision changed in 450 briefs.
- **User decided (2026-12-29):** A, B and C of the mock are built; dates, "ya da" and "çok harcayan" stay limitations. Unseen briefs and Haiku come before the delivery; the AI had proposed Haiku for after it. The holes under "After Wednesday" of 12 are solved too; the AI had proposed to leave the sending as it is. They get their own ticket, 24.
- **User decided (2026-12-29):** The email address in the authors of the commits may be seen. The repository becomes public on the last day. The records are copied with "kaydet" before the delivery, so no script for it. No AI tool besides Claude Code was used.
- **User steered (2026-12-29):** asked for attention to the new finding of `govulncheck` although our code does not call it. GO-2026-6975 is in `go.opentelemetry.io/otel` v1.33.0, which the SDK of Claude brings along; v1.47.0 (2026-10-02) fixes it. Tried in a copy: builds, no finding left.
- **User found an error (2026-12-29):** in the unseen brief 6 the expected tone was "hoş geldin". That is the kind of the message, not its tone, and the same mistake for which Claude lost a brief of the 25. The AI had read the 20 briefs and missed it. Corrected before any run, with two of the same kind the AI then found: 7 ("kış fırsatı") and 11 ("özledik sizi"). All three expect no tone now.
