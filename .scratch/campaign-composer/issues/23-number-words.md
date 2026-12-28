# 23: Words that are also numbers

**What to build:** The marketer is warned when a number in the text comes only from a word of the brief that may be no number, as "altı" in "500 TL altı".

**Blocked by:** 05 (Content and approval), 09 (so that branches do not run beside each other)

**Status:** done (approved by the user on 2026-12-28)

**Estimate:** 40 min, 10 of them the user. **Actual:** about 45 min

- [x] A number without a unit in the text, in digits, whose only source in the brief is a word without a unit, gives a warning that names it
- [x] What the text may hold stays as it is: "iki halı" and "2 halı" are accepted; with %, TL or a unit nothing changes
- [x] No warning if the brief has the number in digits as well

## Trial of the draft

2026-12-28, prototype in a copy outside the repository, on the 220 honest texts of 05 (the two files of that session still existed). "Harder" are the same 220 with every bare number of the brief from 2 up written in words, because only 2 of the 220 briefs have such a word. "Wrong" are the texts with a wrong number that a bare word lets through.

| Variant | 220 texts | Harder | What it misses |
|---|---|---|---|
| A: always warn | 2 warned ("2 halı", "3 gece", both right) | 20 | Nothing without a unit |
| B: only if the next word differs | 0 | 5 | "500 TL altı ürünler" and "6 ürün", "yüz kremi" and "100 krem", "elli yaş altı kadınlara" and "6 kadın" |
| C: as B, but "altı" and "yüz" alone always warn | 0 | 5 | "altı" before a unit or another number: "500 TL altı saat" and "6 saat", "500 TL altı iki ürün" and "8 ürün" |
| **D: as C, and "altı" right after an amount in lira is never a number** (proposed) | 0 | 5 | See the questions |

The next word is the same if one is the beginning of the other or the first four letters agree ("halı", "halıya"). Needless warnings of D: "altı halı" and "6 halı", "yüz kişiye" and "100 kişiye", "iki yeni halı" and "2 halı", "üç al" and "3 ürün al", "500 TL'ye altı ay garanti" and "6 ay".

## Paths

From the look from outside (2026-12-28, Sonnet 5.6, 52,000 tokens, 24 s), in its order.

| # | Path, and what the person who gets the message would experience | Closed by |
|---|---|---|
| 1 | The marketer overlooks the warning and approves: a wrong number | It only warns, decided in the ticket. The text itself is above the warning |
| 2 | The warning is missing after a reload, in another tab or after a lost answer: a wrong number | Computed from the stored text at every read (`internal/httpapi/content.go:64`); row 9 |
| 3 | Another tab produced a new text, the old one is on the screen: a number nobody saw | An approval of another version is refused (`internal/db/approval.go:254`), as in 08 |
| 4 | The number also stands in the brief as a condition, "son 6 ayda": "6 ürün" passes, "%6" is refused | Tried: no warning for "6 ürün". Question 3 |
| 5 | Other words: "altındaki", "altın", "yüzünden", "yüzlerce" are no numbers, the text is refused; "servise bin", "yedi" and "kırk yılda bir" warn | Tried; rows 1, 4 |
| 6 | "500 TL ALTI", "YÜZ BAKIM" warn; "alti", "yuz" are no numbers, the text is refused | Tried; row 3 |
| 7 | Only one field is looked at: a wrong number in the email | Row 2 |
| 8 | "100'lük set", "1.000" warn; "%100", "100TL", "1 000" are refused | Tried; row 3 |
| 9 | A right number is warned about; the marketer rewrites a good text or learns to skip warnings | Trial above: 0 of 220, 5 of 220 in the harder set; row 5 |
| 10 | The words of the warning say more than is known | Question 4: it says "may be" and names the word; row 8 |
| 11 | A new production to get rid of the warning: work lost, paid twice | One production at a time (05); there is no editing by hand yet (07) |

## Test scope

**Status:** approved by the user (2026-12-28), with the four answers below.

**Questions**

1. Variant D, with its needless warnings: yes.
2. "altı" right after an amount also warns when the number of the text has a unit ("6 saat"): yes; the text is accepted as before.
3. No warning if the brief has the number in digits, bare or with a unit ("son 6 ayda" and "6 ürün"); a warning if it has only %6 or 6 TL: yes.
4. The sentence: "SMS: 6 için brief'te yalnızca “altı” sözcüğü var; orada bir sayı olmayabilir."

| # | Case | Expected | Basis |
|---|---|---|---|
| **B1. A number that only a word gives is warned about** | | | |
| 1 | "altı", "yüz", "kırk", "bin", "yedi" of the brief meaning something else; another number of products in digits | Accepted, one warning with the number and the word | Criterion 1 |
| 2 | The same in the SMS, the subject, the body; a channel that is off | A warning for each field; none for the channel that is off | Criterion 1, path 7 |
| 3 | In capitals; with an ending ("100'lük"); "1.000" | A warning | Paths 6, 8 |
| 4 | "altı" and "yüz" alone, the next word the same ("500 TL altı ürünler", "6 ürün"; "yüz kremi", "100 krem") | A warning | Trial, question 1 |
| 5 | Every number word but these two, the next word the same, with and without an ending ("iki halı", "2 halıya"); "üç al iki öde", "3 al 2 öde" | Accepted, no warning | Criterion 2 |
| 6 | The brief also has the number in digits, bare or with a unit; in words with a unit; only as %6 or 6 TL | None; none; a warning | Criterion 3, question 3 |
| 7 | Text with %, TL, a unit, or the number in words | As today, no new warning; what is refused stays refused | Criterion 2 |
| 8 | Through the API | One Turkish sentence with the number and the word | Path 10 |
| 9 | Through the running process: a text put into the database, read twice | The same warning both times. The mock never writes such a text, so the database is the only way there | Path 2 |
| **B2. "altı" after an amount is never a number** | | | |
| 10 | "500 TL altı", "₺500 altı", "beş yüz lira altı" before every unit and before another number; "6 saat", "8 ürün" | A warning | Question 2 |
| 11 | "500 TL, altı ay geçerli"; the text says "500 TL altı saat" in words | No warning | Question 2 |

The mutation list gets a fault for each condition.

**Added after the approval** (user, 2026-12-28):

| # | Case | Expected | Basis |
|---|---|---|---|
| **B3. A ₺ or % belongs to one number** | | | |
| 12 | "Son fiyat 500₺ 3 gün geçerli" and "3 TL"; "500₺ altı ürünler" and "6 TL"; "20% altı ürünler" and "%6" | Refused | Hole from 05, found in 23 |
| 13 | The amount itself in every spelling, "3 gün", lists such as "₺500 ₺300" | Accepted as before | Criterion 2 |
| 14 | "İlk 100 ₺50 kazanır" and "50 TL"; and "100 TL". "20% 3 gün" and "%20"; and "%3" | Accepted; refused. Accepted; refused | Side effect of the fix, found in review |

## Matrix

The ticket adds no endpoint and no statement that writes; the warning is computed at every read.

| Action | Twice | At once | Answer lost | Cut off | Slow database | Restart | Clock moved | Stale data | At the limit |
|---|---|---|---|---|---|---|---|---|---|
| Show the warning: `GET /api/campaigns/{id}` | TestLoginOfTheProcessWarningAboutAWordNumberAtEveryRead | none: a pure function of the stored text and brief, nothing is written | none: the next read computes it again | none: text and warnings are in one answer | none: text, brief and rule are read in one row before it | none: nothing is kept in memory | none: no time is used | TestAnApprovalOfAnOldVersionIsRefused | TestATextOfManyNumbersIsCheckedInTime |

## Test report

On the last commit of code, 6cddf58: the web tests and the Go tests of `make test`, run side by side as two projects, pass (129 web tests, 11 Go packages); `make test-mutation`: 504 of 504 caught. Files without a folder are in `internal/content`.

**Not covered**

| Case | What the marketer and the person who gets the message would experience | Tried |
|---|---|---|
| A word that is no number before the same next word: "servise bin kampanyasını" and "1000 kampanya", "Müşteri yedi ürün" and "7 ürün", "kırk yılda bir" and "40 yılda bir" | No warning; a person may get a number the brief does not mean. The price of variant D, approved | Accepted, 0 warnings |
| The number also stands in the brief in digits: "500 TL altı sepetler, son 6 ayda" and "6 ürün" | The same. Criterion 3, approved | Accepted, 0 warnings |
| "500 liranın altı saat" and "6 saat" | The same: "liranın" is not read as an amount | Accepted, 0 warnings |
| The text says it in words: "500 TL altı saat" and "altı saat sürecek" | A duration nobody gave. Row 11, approved | Accepted, 0 warnings |
| "altı yedi ürün" and "13 ürün" | A number that is not in the brief; from 05 | Accepted, 0 warnings |
| A sign between two spaces, or before a number in words: "20 % 3 gün" and "%3", "100 ₺ 50" or "100 ₺ elli" and "100 TL", "100 % elli" and "%100" | A percentage or an amount the brief may not mean; from 05 | Accepted, 0 warnings |
| "500₺300" and "300 TL" | A right amount is refused: a second call, at worst an error | Refused |
| A removed link between the word and the next one: "iki shop.com halı" and "2 halı" | No warning about a word that a link separates; harmless here, "iki" is a number | Accepted, no warning about the number |

**Closed elsewhere:** the marketer may approve without reading a warning (decided: it only warns). The screen shows every warning the API sends (`web/src/views/CampaignContent.test.ts:312`); nothing in `web/` changed.

**Covered**

Known by: red = seen failing by assertion before the code; fault = planted fault (mutation list, or by hand in a copy).

| Test (file:line) | Case and expected result | Fault that breaks it | Criterion / row | Known by |
|---|---|---|---|---|
| word_numbers_test.go:42 TestANumberThatOnlyAWordGivesIsWarnedAbout | altı, yüz, kırk, bin, yedi meaning something else; 3 letters in common; no next word: one warning with number and word | no next word is the same word; three letters are a same word | C1 / 1 | red, fault |
| word_numbers_test.go:61 ...InEveryFieldThatIsOn | sms, subject, body; a channel off gets none | (field loop is the existing one) | C1 / 2 | red |
| word_numbers_test.go:83 ...InCapitalsWithAnEndingAndWithAPoint | ALTI, YÜZ, 100'lük, 1.000 warn; word as the brief writes it | (value and case are the existing reader) | paths 6, 8 / 3 | red |
| word_numbers_test.go:95 TestAltiAndYuzAloneAreWarnedAboutBeforeTheSameWord | "500 TL altı ürünleri"/"6 ürün", "yüz kremi"/"100 krem" warn | yüz is like any word | Q1 / 4 | red, fault |
| word_numbers_test.go:105 TestAWordNumberBeforeTheSameWordIsNotWarnedAbout | all 19 other number words with a same next word, prefix, four letters, "üç al": none; "bir" stays refused | every next word is another one; a beginning / four letters are no same word; bir is a number | C2 / 5 | passes from start; fault |
| word_numbers_test.go:136 ...InDigitsOrWithAUnitIsNotWarnedAbout | brief also has digits, or the word has a unit: none; only %6 or 6 TL: warning | one doubtful source is enough; digits of the brief are doubtful; a word with a unit is doubtful | C3, Q3 / 6 | warning part red; rest fault |
| word_numbers_test.go:157 TestATextWithAKindOrInWordsIsAsBefore | %, TL, unit refused as before; words accepted; no word warning | any kind is allowed (by hand) | C2 / 7 | passes from start; fault |
| word_numbers_test.go:172 ...StandsTwiceIsWarnedAboutOnce | one warning | (existing dedupe) | 1 | red |
| many_numbers_test.go:12 TestATextOfManyNumbersIsCheckedInTime | greatest brief and texts, 4 shapes, under 2 s | brief read again for every number (by hand) | time | passes from start; fault |
| httpapi/word_warning_test.go:9 | the exact Turkish sentence | (sentence) | path 10 / 8 | red |
| cmd/api/word_warning_test.go:15 | text put into the database, read twice: same warning | (wiring) | path 2 / 9 | red |
| under_amount_test.go:12 TestAltiRightAfterAnAmountInLira... | 7 amounts (500₺ included) x 7 units, "6 <unit>" and "6 ürün"; before iki, yüz, bin: warning | after an amount altı may be a number; the word is named with its kind | Q2 / 10 | red, fault |
| under_amount_test.go:32 TestAltiThatDoesNotStandRightAfter... | something between, not lira, not first word altı, text in words, digits in brief, % / TL text: none | altı anywhere after an amount; any word after an amount; altı after any number; number in words of a text / percentage / amount warned | Q2 / 11 | passes from start; fault |
| single_word_test.go:6 TestALongerNumber... | "yüz on", "altı yüz" with same next word: none | a longer number counts as alone | 4 | passes from start; fault |
| single_word_test.go:12 TestPunctuationAfterBothNumbers... | "yedi," and "7,": warning | punctuation is a next word | 1 | passes from start; fault |
| single_word_test.go:17 TestAltiAloneAwayFromAnAmount... | "altı halı"/"6 halı": warning | altı is like any word | 4 | passes from start; fault |
| sign_once_test.go:7 TestASignOfTheNumberBeforeIsNotReadAgain | "500₺ 3 gün" gives no "3 TL"; "500₺ altı" and "500 ₺ altı" give no "6 TL"; "20% altı" gives no "%6": refused | a % / lira sign of the number before is read again; a sign that ends a number is free; the number before takes no sign with it | user, ₺ fix | red, fault |
| sign_once_test.go:22 TestASignStillBelongsToItsOwnNumber | the amount in each spelling, "3 gün", "₺500 ₺300", "%20 %30", "%20 indirim": accepted | a % / lira sign right after a number is lost; a lira sign before a number is not read | user, ₺ fix | "3 gün" red; rest passes from start, fault |
| sign_touch_test.go:6 TestASignGoesWithTheNumberItTouches | "100 ₺50": 50 TL, ₺50, 100 accepted, 100 TL refused; "20% 3 gün": %20, 3 gün accepted, %3 refused | a sign always belongs to the number before; a sign that touches the next number stays before; a number takes every % / lira sign after it | user, sign rule | red, fault |
| sign_touch_test.go:23 TestASignBetweenTwoSpacesAndSignsThatTouch... | spaced ₺ stays, spaced % goes on; touching signs and lists as before | a spaced percent sign stays before; a spaced lira sign goes on; a sign that touches the number before may leave it | user, sign rule | passes from start; fault |

## Comments

- **2026-12-28, found by the subagent while building B2:** "500₺ altı" was read as "₺6". The main session found on trying it that it is wider and has nothing to do with number words: with "Son fiyat 500₺ 3 gün geçerli" the SMS "3 TL" was accepted without a warning. The ticket says that what a text may hold stays as it is, so the user was asked; the user approved the fix in this ticket, tried in a copy before (of the 220 honest texts 5 are refused, as before).
- **2026-12-28, test changed with the approval of the user:** the test of B2 expected the warning to name "6" for "6 saat"; it names the number with its unit, as the other warnings do.
- **2026-12-28, found by the subagent, closed in review:** the first fix of ₺ gave the sign to the number before even where it touches the next one, so with "İlk 100 ₺50 kazanır" the right "50 TL" was refused, which 05 had accepted. The main session had proposed that fix as tried; its trial had no such case. Now a sign goes with the number it touches (577e23b); that also closes "20% 3 gün" and "%3", which the user had been told would stay open.
- **Review by the main session:** whole diff read; the four red commits run in copies, each fails by assertion (also the tests of the API and of the process at bafcd4a); all rows under "Not covered" run on the last code. The look from outside cost 52,000 tokens and 24 s; it named nothing beyond the trial that led to a change.
- **2026-12-28, user, on the presentation:** no more effort on wordings that get no warning; what the LLM understood is shown to the approver as it was understood, no reading of intentions. The rows under "Not covered" stay as known limits (`DECISIONS.md`).
- **2026-12-28, user, before the merge:** asked how far numbers in the texts of the real Claude can be foreseen without having seen it at work, whether it is not better to deepen these tests after Claude is connected, and pointed to the scope. The AI agreed: the 220 texts were written by agents, not in the app. Approved by the user: 23 ends as it is, and 06 gets the criterion "In the eval, the numbers of real texts that are refused or warned about are counted, right and wrong; the text checks change only for a case seen there".
- **2026-12-28, user, with the approval:** the mock will be improved as well once the real Claude is in use (for the way, see the note on recordings in `04-clarification.md`).

## Handoff

- **Next:** 10 (sending, with 11). It needs a design note, which also covers 12, and has two subagents, the blind check and faults planted by the main session. It has no draft.
- **For 10:** nothing in 23 touches sending. What 10 needs from the provider is in the handoff of 09; two criteria of 10 come from trials (a key used again after the tables were emptied, messages that can be deleted).
- **For 06:** the 220 texts of the trial were written by agents and are not in the repository. They say little about Claude; the criterion added to 06 replaces them.
- **To avoid:** rules for wordings nobody has seen. The user stopped it in 23; ask what real case a rule is for before proposing it.
- **Methods that worked:** a variant tried in a copy, with its numbers, before the question; after a fix, the cases next to it (a sign between two numbers), which the first trial of the ₺ fix lacked.
- **Whole mutation list:** 504 faults, 5 min 18 s, alone on the machine.
