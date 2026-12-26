# 03: From a clear brief to a segment

**What to build:** The marketer writes a clear brief; the mock LLM proposes a segment with tools; the screen shows readable conditions and the number of people.

**Blocked by:** 02 (Segment rule), 21 (Database role, seed switch and audit)

**Status:** ready-for-agent

- [ ] When the brief is sent, the backend opens the campaign record; Claude has no tool for creating a campaign or sending
- [ ] The LLM interface is shared by the mock and the real implementation; in the segment stage only `propose_segment`, `ask_clarification` and `report_unsupported` are defined
- [ ] The LLM produces a flat list; the connecting layer turns it into a tree. Several roots, a cycle and a missing parent are rejected
- [ ] The tree is built anew for every LLM response, stays inside the function that builds it and is not used after `segment.New`; the rest of the code sees only a `segment.Rule`. Two briefs handled at the same time do not affect each other's rule, and this is tested
- [ ] For an invalid rule the errors go back to the LLM, which can correct it; the loop ends after 5 steps and the screen shows an understandable error
- [ ] The result of `propose_segment` contains only the number of people; no personal data goes to the LLM, and this is tested
- [ ] The brief is passed as untrusted data, separately from the system instructions
- [ ] The mock LLM recognizes patterns for city, number of days, cart, purchase, number of orders, spending and discount rate; when it does not recognize a brief it invents no segment and shows example briefs
- [ ] The screen says that the mock LLM is in use
- [ ] A rule that covers everyone (without conditions, or with the `Everyone` mark of 02) shows a prominent "everyone" warning; the numbers of selected and reachable people are shown together
- [ ] A stored rule is validated again every time it is read; an invalid record gives an error, selects nobody and does not become "everyone"
- [ ] Campaigns appear in the list and reopen where they left off when the page is refreshed
- [ ] A request that changes data and comes from another website is rejected; since there is no login, any page open in the browser could otherwise send one. Requests from the app itself work
- [ ] The size of a request body and the length of a brief are limited; above the limit nothing is stored, the LLM is not called and the screen shows an understandable error
- [ ] Counting people has a time limit; when it is exceeded, the query is cancelled in the database too and the screen shows an understandable error instead of a number

## Draft

Written while ticket 21 was in progress and updated with its findings. Not presented to the user, nothing tried. The session of 03 checks it against the code, tries the proposals and adds the design note.

**Gaps**

- The criteria cover a clear brief only. When the LLM calls `ask_clarification` or `report_unsupported`, the full screens belong to 04; what 03 shows until then is not written.
- "The errors go back to the LLM": violations name the field but not the accepted range, and their texts are in Turkish.
- The criteria do not say what the campaign looks like when the process stops in the middle of the loop, or when the LLM gives an error.
- "Reopen where they left off" needs a list of states; only those of 03 are known today, 08 and 14 add more.
- How long a brief may be is not decided.
- `propose_segment` returns only the number of people, but not which number: selected, reachable, per channel.
- The mock has to work through the same loop as Claude, otherwise correcting an invalid rule is tested only with a fake.
- `campaign_app` can only read. The campaign table needs `SELECT`, `INSERT` and `UPDATE`, by column where possible, and no `DELETE`; `appRights` and test 2 of 21 (what is refused) grow with it.
- Every criterion needs a test through the code the process uses, `main.go` included (`CLAUDE.md`, "TDD"): the choice of the mock LLM is wired there.
- `Violation.Path` counts children in the tree, while the LLM knows its own item identifiers; the connecting layer has to translate.
- A one-day range reads "5 Kasım 2025 - 5 Kasım 2025 arasında" on screen (handoff of 02).

**Decided by the user (2026-12-27), to go into the scope**

- The first test closes the gap left by 21: it runs `run()` from end to end with a real PostgreSQL, sends a real HTTP request and checks that the request reaches the database as `campaign_app`. For that `run()` takes its settings and its address from outside. The browser test of 19 would not notice a wrong role.
- The scope lists the expected commits, for the user's approval. Documents take two commits: scope approved, ticket closed.

**Questions**

| # | Question | Proposed answer |
|---|---|---|
| Q1 | Do violations state the accepted range? | Yes, in the message ("1-3650 gün"). Claude corrects from it and a later rule editor could show it |
| Q2 | Is the brief handled inside the request, or in the background? | Inside the request, with one time limit for the whole loop. The campaign is stored first, so a refresh finds it. The mock answers at once; 05 adds streaming anyway |
| Q3 | A campaign whose loop was cut off by a restart? | It is shown as interrupted, with "try again" on the same campaign; nothing is retried by itself |
| Q4 | What do `ask_clarification` and `report_unsupported` show in 03? | The question or the reason as plain text and the advice to change the brief; answering comes with 04 |
| Q5 | How is the rule stored? | `jsonb` in a format of our own with a version number, separate from the LLM's flat list; read back only through `segment.New` |
| Q6 | Which numbers does `propose_segment` return? | The selected and reachable totals and the "everyone" mark: Claude can notice a rule that is far too wide. No numbers per channel |
| Q7 | Longest brief and request body? | 2,000 characters, 16 KB |
| Q8 | Time limit of the count? | 5 seconds, as for the other queries; `statement_timeout` in the database as a second guard if the connection breaks. With JIT off the heavy rule takes 0.2 s among 5,000 people and 6.7 s among 100,000, so 5 seconds is only reached far above our scale |
| Q9 | How are requests from other websites rejected? | `http.CrossOriginProtection` of the standard library, on every route that changes data |
| Q10 | An amount or number of days the mock recognizes only in part ("son 30 gün ve hafta sonu")? | It treats the brief as not recognized; it never builds a rule from the half it understood |
| Q11 | A brief the mock does not recognize: is a campaign stored? | Yes, in the state "not recognized", so that every brief sent is visible |
| Q12 | Several tool calls in one LLM response? | Exactly one is accepted; otherwise the error goes back and counts as a step |
| Q13 | The one-day range on screen? | "5 Kasım 2025 tarihinde" |
