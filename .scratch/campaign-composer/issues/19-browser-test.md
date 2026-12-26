# 19: Browser test

**What to build:** A single Playwright scenario verifies that the whole flow, from the example brief to the dashboard, works in a real browser.

**Blocked by:** 04 (Clarification, defaults and unsupported conditions), 07 (Editing and preview), 13 (Live dashboard)

**Status:** ready-for-agent

- [ ] Scenario: example brief, clarification answer, segment, streaming content, editing, approval, and the messages completing on the dashboard
- [ ] It runs inside `make test`, with Docker only and the mock LLM
- [ ] No fixed waiting times are used; it passes in 5 consecutive runs
- [ ] A screenshot is kept when it fails
