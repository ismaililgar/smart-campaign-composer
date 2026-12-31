# 25: Design of the screens

**What to build:** The screens look like one finished product: aligned, readable, with states and errors that are seen at a glance. Only the look changes.

**Blocked by:** nothing. Plain; the code of the page that reads again is in it too

**Status:** done (approved by the user on 2027-01-01)

**Estimate:** 1 h, 25 min of them the user (proposed). Not done at 14:00 on 2027-01-01: the work stops, the user gets a proposal of what to cut, and no half design is merged. **Actual:** about 16 min until the presentation, by the hook

- [x] Every screen of the main flow follows one design: colors, type scale, spacing, states, messages, buttons
- [x] No feature is added, removed or changed; texts, behavior, `data-test` names and the expectations of the existing tests stay
- [x] No new package, no component library, nothing loaded from outside
- [x] Text has a contrast of at least 4.5, borders of fields and buttons and the focus at least 3; everything that can be used shows the keyboard focus
- [x] On a window 390 px wide nothing but the table of the sending scrolls sideways
- [x] A page that finds no text for several reads after the segment shows the text once it is written; the limitation in the README goes
- [x] The same steps are photographed before and after

## Design

- **Where:** one stylesheet, `web/src/style.css`, with the colors as variables; the repeated scoped styles of the components go. Templates get only classes, wrappers and the parentheses of a state in a span that is hidden to the eye.
- **Colors:** page `#f4f6f7`, cards white, text `#1c2730`, secondary `#55636f`, one accent `#0f6070` for links, the main button and the focus.
- **Type:** the font of the system; 24 px for the page, 18 px for a section, 16 px for text, 13 px for labels and notes. Numbers in tables have equal width.
- **Spacing:** steps of 4 px; a card per section, 20 px inside, 16 px between; text at most 52 rem wide.
- **States:** a label with the text of today and a color: grey for preparing, interrupted and stopped; accent for ready, sending and stopping; green for completed; amber for a question, not supported, not recognized and rewrite; red for failed. The text says it, the color only helps.
- **Messages:** red for what failed, amber for a warning or a question before something that cannot be taken back; both with a border on the left.
- **Buttons:** one filled main button per step (send, answer, save, approve); the others outlined; stop in red. At least 40 px high.

## Test scope

**Status:** approved by the user (2027-01-01), with the design and the changed test. The look itself is checked by hand with the pictures, by a calculation of the contrast and by walking through with the keyboard; the existing tests hold texts and behavior.

| # | Case | Expected | Tried |
|---|---|---|---|
| 1 | The segment is ready, five reads find no text, then it is there | The page shows the text without a refresh | In a copy: fails with the code of today, passes with 10 more reads |
| 2 | No text ever begins | At most 10 more reads, then none (60 s watched) | In a copy: passes |

Test that would change: "does not go on reading if no text begins" (`web/src/views/CampaignContent.test.ts`).

| Was | Becomes | Why |
|---|---|---|
| At most 2 reads within 10 s | At most 11 reads within 60 s | The page has to read on for as long as the text can still begin. Before a text begins the server may wait for the database, for at most 5 s per write; 10 reads, a second apart, are twice that |

## Test report

**Not covered**

| Case | What the marketer would experience | Tried |
|---|---|---|
| A later change breaks the look | Something is crooked or hard to read; texts and behavior are held by the tests | 21 steps photographed wide (1280 px) and narrow (390 px), before and after, and looked at |
| Contrast, width and focus after a later change | A text that is hard to read, a page that scrolls sideways | Measured once in Chromium on all 42 pictures: lowest contrast 5.2, nothing wider than the window; with Tab 7 of 7, 3 of 3 and 13 of 13 controls reached on three screens, each with a visible focus |
| Safari and Firefox | Small differences in fields and check boxes | Only Chromium was run; the stylesheet has no rule for one browser alone |
| The text begins later than ten reads after the segment | "Hazır" without a text until the page is loaded again | By the limits in the code: a write waits at most 5 s, the page reads for 10 s |

**Covered** (`web/src/views/CampaignContent.test.ts`)

| Case and result | Breaks with |
|---|---|
| Five reads find no text, the sixth does: it is shown | One read only: red at `0a00425` in a copy, 340 others pass |
| No text ever begins: at most 11 reads in 60 s | Reading on without an end: 61 reads, the test fails (planted in a copy) |
| Texts and `data-test` names are as before | The 340 older tests, unchanged but for the one approved; the list of names in the templates is identical |

`make test-mutation` was not run again: it plants faults in Go code only, and nothing under `cmd`, `internal` and `tools` changed since its last run.

`make test` at the commit of the design: exit 0 in 6 min 15 s, 341 Vue tests, 17 Go packages, 4 browser tests.

## Handoff

- **Next:** the guides for whoever reads the repository (commits, `DECISIONS.md`, `ai-sessions/README.md`) and the errors in documents that the reports found, on `main`. Then the last steps of 20's handoff: "kaydet" in a new session, the scan of the new records with their images, the push, a clean clone from GitHub, the mail (user).
- The repository on GitHub is public already, not private as 20 says: every push is seen at once.
- The script of the pictures and measurements is not in the repository; the pictures are in `~/Developer/insider-reports/tasarim/`.
