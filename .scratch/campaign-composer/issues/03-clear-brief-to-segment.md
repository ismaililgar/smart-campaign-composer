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
