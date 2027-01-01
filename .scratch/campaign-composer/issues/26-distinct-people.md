# 26: The total of the people is named for what it counts

**What to build:** The table of selected and reachable people says that its last column counts different people, not messages.

**Blocked by:** nothing

**Status:** ready-for-agent

**Estimate:** 30 min, 5 of them the user.

- [x] The last column is headed "Farklı kişi" and a note under the table says that a person with messages on both channels counts once
- [x] The numbers and the table of the sending stay as they are

## Test scope

**Status:** approved by the user (2027-01-01), with the label and the note as proposed.

| # | Case | Expected | Basis |
|---|---|---|---|
| 1 | The page of a campaign that is not approved | Header "Farklı kişi", the same numbers, the note "İki kanaldan da mesaj alacak kişi bir kez sayılır." | Criteria 1, 2 |

The change of the header is a change of one existing test line, which followed "Toplam".

## Test report

**Not covered**

| Case | What the marketer would experience | Tried |
|---|---|---|
| The look of the header and the note | A header that wraps or a note that is hard to see | Seen in Chrome in an installation from a fresh clone, two campaigns: one line each, 203 / 183 / 269 and 3.487 / 2.961 / 4.418, no error in the console |

**Covered**

| Case | Fault that breaks the test | Criterion | Where |
|---|---|---|---|
| Header "Farklı kişi", the same numbers, the note | The old header (red run); the new header without the note (red run) | 1, 2 | `web/src/views/CampaignView.test.ts:92` |

The parts of `make test`, one after the other: type check and 341 web tests passed, 4 browser tests passed. The Go tests failed once and passed once:

- First run, while a page was tried in the browser: `TestLoginOfTheProcessCutOffDuringAnApproval/the_answer_is_lost` failed with "9 cuts, 9 left nothing, 0 left all: the commit was not reached". The other 16 packages passed.
- That test alone, 15 times: passed. All Go tests again with nothing beside them: passed.
- No Go file differs from `main`. No cut left half an approval and every repeated approval got through; what failed is the check that one of the cuts meets the commit. Likely cause, read from the code and not proven: the test cuts at the n-th message, and the number of messages differs between a new and a reused connection.

`make test-mutation` was not run: its list has no fault in `web/`, and no Go file changed.

## Comments

- 2027-01-01: The user looked at the numbers of the brief of the case, 203 SMS, 183 email, 269 "Toplam", and took the total for wrong. The AI checked the database: 117 people are in both channels, 203 + 183 - 117 = 269, so the number is right and the word misleads; "Toplam" in the table of the sending counts messages. The AI proposed the label "Farklı kişi" and the note; the user agreed and asked that nothing else break.
- 2027-01-01: The first version of the test report said that all tests had passed. That was wrong: the exit code read was that of `tail`, not of the tests. Corrected above.
