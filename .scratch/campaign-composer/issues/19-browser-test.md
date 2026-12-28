# 19: Browser test

**What to build:** A single Playwright scenario verifies that the whole flow, from the example brief to the dashboard, works in a real browser.

**Blocked by:** 04 (Clarification, defaults and unsupported conditions), 07 (Streaming content, editing and preview), 13 (Live dashboard and metrics)

**Status:** ready-for-agent

**Estimate:** 1 h. **Actual:** -

**Must have (user, 2026-12-28), after 05 and 13:** 0.75 h of the estimate. Protects the marketer from approving something the page shows wrongly.

- [ ] In a real browser against the running `api` with the mock: a brief, its texts with the line breaks of the email, the approval and the receipt with the same numbers as the button
- [ ] A second campaign with the same rule shows the first one, and can be approved only after the separate confirmation
- [ ] Both still hold after a reload of the page

**Good to have,** the whole flow:

- [ ] Scenario: example brief, clarification answer, segment, streaming content, editing, approval, and the messages completing on the dashboard
- [ ] It runs inside `make test`, with Docker only and the mock LLM
- [ ] No fixed waiting times are used; it passes in 5 consecutive runs
- [ ] A screenshot is kept when it fails
