# 19: Browser test

**What to build:** A single Playwright scenario verifies that the whole flow, from the example brief to the dashboard, works in a real browser.

**Blocked by:** 04 (Clarification, defaults and unsupported conditions), 07 (Streaming content, editing and preview), 13 (Live dashboard and metrics)

**Status:** done

**Estimate:** 1 h. **Actual:** in the time of 13.

**Must have (user, 2026-12-28), after 05 and 13:** 0.75 h of the estimate. Protects the marketer from approving something the page shows wrongly.

- [x] In a real browser against the running `api` with the mock: a brief, its texts with the line breaks of the email, the approval and the receipt with the same numbers as the button
- [x] A second campaign with the same rule shows the first one, and can be approved only after the separate confirmation
- [x] Both still hold after a reload of the page

**Good to have,** the whole flow:

- [x] Scenario: example brief, clarification answer, segment, streaming content, editing, approval, and the messages completing on the dashboard
- [x] It runs inside `make test`, with Docker only and the mock LLM
- [x] No fixed waiting times are used; it passes in 5 consecutive runs
- [x] A screenshot is kept when it fails

## Test scope

**Status:** approved by the user (2026-12-29), with S6 and S7 of ticket 13 as proposed: the whole flow.

| # | Case | Expected | Basis |
|---|---|---|---|
| 11 | Example brief, answer, live text, edit, approval, completion on the dashboard | The receipt has the numbers of the button; the line breaks of the email stay | Must have 1, scenario |
| 12 | A second campaign with the same rule | Shows the first one; can be approved only after the separate confirmation | Must have 2 |
| 13 | Reload during 11 and 12; 5 runs in a row; a failure | Nothing changes; 5 of 5 pass; a screenshot is kept | Must have 3, the rest |

## Questions

| # | Question | Answer |
|---|---|---|
| S6 | How much of this ticket | All of it, inside `make test`, with the errors of the provider switched off: the chaos test has those. Tried: 8 of 8 runs, 6.4 s each. Not tried inside `make test` when asked. **Approved** |
| S7 | Package and browser | `@playwright/test` 1.66.1 (12 days old, Apache-2.0, 3 packages, `npm audit` 0) on `node` slim with Chromium's headless shell: 1.32 GB, the official image has 3.58 GB. Tried. **Approved** |

Found while trying: the browser has to share the network of `api`, because over `http://api:8080` it offers no `crypto.randomUUID` and no brief can be sent. A text with a 13-digit number is refused one time in ten as a card number.

## Test report

Both tests pass from the start, so each is known by planted faults: the app was built with one fault at a time. Without a fault they passed in the same runs. 5 of 5 runs in a row passed (6.3 and 2.7 s), and they pass inside `make test` with the small image (S6, S7).

**Not covered**

| Case | What the marketer / the person would experience | Tried | Why no test |
|---|---|---|---|
| Firefox and WebKit, the engine of Safari | Something could look or behave differently there after a later change | Both tests pass in both (7.6 and 3.2 s, 7.5 and 2.9 s), run by hand | Their image has 3.58 GB; `make test` has Chromium only |
| The real Claude in the browser | Longer waits, larger pieces of text | Not possible without an API key | 06 |

**Covered**

| File:line | Case and expected result | Fault that breaks it |
|---|---|---|
| e2e/campaign.spec.ts:25 | Example brief, answer to the question, the text while it is written | The live text is not shown |
| | The edited email keeps its line breaks, also after a reload | Line breaks shown as spaces |
| | The receipt has the numbers of the button, also after a reload | The receipt shows the SMS number for the email |
| | The table fits while it is sent | The table before `90884c9` |
| | The dashboard counts to "Tamamlandı" by itself | Summaries are ignored |
| e2e/campaign.spec.ts:81 | A second campaign names the first one, also after a reload | Repeats are not shown |
| | Closed until the separate confirmation | The button is open without it |

Each of the 7 failures left a screenshot in `e2e/results/`.

## Comments

- **User, 2026-12-29:** asked why the scope of 19 was empty. The AI had put both tickets into one table with rows that were only headings; the scope of 19 were rows 11 to 13. Each ticket now has its own table.
- **Branch:** the commits of 19 stand on `ticket/13`, because both tickets shared one session; the user approved one merge for both (2026-12-29).

## Handoff

- See the handoff of `13-live-dashboard.md`.
