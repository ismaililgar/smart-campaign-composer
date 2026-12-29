# 20: Delivery

**What to build:** Someone seeing the project for the first time installs it, tries it and learns its limits from the README alone.

**Blocked by:** every must have ticket (`DECISIONS.md`, "Scope and order until the delivery"); a ticket not done is written in the README

**Status:** ready-for-agent

**Estimate:** 3 h, 70 min of them the user (was 2 h; the mock and the unseen briefs were added by the user, 2026-12-29); target Friday 2027-01-01 15:00, deadline 17:00. **Actual:** -

- [ ] In a clean copy, `docker compose up` and `make test` work without `.env`; their output is verified
- [ ] The README covers setup, a short architecture, the flows to try and the known limitations; it explains why the case's brief starts with a question
- [ ] `make audit` is run again and the images are looked at once more by hand; the remaining findings are written in the README's known limitations (see `DECISIONS.md`, "`npm audit` findings" and "Third-party packages and images")
- [ ] The README links to the evidence of the trial with the real Claude
- [ ] The mock is improved from the real answers of Claude in `eval/results/` (moved from 06; user, 2026-12-29). Settled with the scope: A, B and C below
- [ ] `README.md`, `DECISIONS.md`, `GLOSSARY.md`, the ADR, `CLAUDE.md` and `docs/agents/` are compared with the code; every command in them is run
- [ ] Finished tickets are `done`; those not done are stated in the README
- [ ] The skills in use really support the project; unused ones are removed
- [ ] `ai-sessions/` contains the masked raw records of all sessions; every line is valid JSON
- [ ] The repository and its history are scanned for keys, emails and personal data
- [ ] New briefs that neither the prompt, the checks nor their author have seen are run with the real Claude, and the 25 briefs with Claude Haiku (moved from 06, "After Wednesday"). The user sees the cost before each paid run
- [ ] `go.opentelemetry.io/otel` is at a version without GO-2026-6975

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

## Comments

- **2026-12-29, scope.** Tried by the AI before the approval, in copies without `.env`: `docker compose up` ready in 17 s with a filled cache; the three parts of `make test` one by one pass; `make audit` passes. A prototype of A, B and C: 10 of 25 briefs instead of 7, wrong people without a question 0 instead of 1, no decision changed in 450 briefs.
- **User decided (2026-12-29):** A, B and C of the mock are built; dates, "ya da" and "çok harcayan" stay limitations. Unseen briefs and Haiku come before the delivery; the AI had proposed Haiku for after it. The holes under "After Wednesday" of 12 are solved too; the AI had proposed to leave the sending as it is. They get their own ticket, 24.
- **User decided (2026-12-29):** The email address in the authors of the commits may be seen. The repository becomes public on the last day. The records are copied with "kaydet" before the delivery, so no script for it. No AI tool besides Claude Code was used.
- **User steered (2026-12-29):** asked for attention to the new finding of `govulncheck` although our code does not call it. GO-2026-6975 is in `go.opentelemetry.io/otel` v1.33.0, which the SDK of Claude brings along; v1.47.0 (2026-10-02) fixes it. Tried in a copy: builds, no finding left.
