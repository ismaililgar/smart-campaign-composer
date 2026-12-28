# 23: Words that are also numbers

**What to build:** The marketer is warned when a number in the text comes only from a word of the brief that may be no number, as "altı" in "500 TL altı".

**Blocked by:** 05 (Content and approval), 09 (so that branches do not run beside each other)

**Status:** ready-for-agent; before 10, decided by the user on 2026-12-28

**Estimate:** 40 min, 10 of them the user. **Actual:** -

- [ ] A number without a unit in the text, in digits, whose only source in the brief is a word without a unit, gives a warning that names it
- [ ] What the text may hold stays as it is: "iki halı" and "2 halı" are accepted; with %, TL or a unit nothing changes
- [ ] No warning if the brief has the number in digits as well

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

## Matrix

The ticket adds no endpoint and no statement that writes; the warning is computed at every read.

| Action | Twice | At once | Answer lost | Cut off | Slow database | Restart | Clock moved | Stale data | At the limit |
|---|---|---|---|---|---|---|---|---|---|
| Show the warning: `GET /api/campaigns/{id}` | row 9 | none: a pure function of the stored text and brief, nothing is written | none: the next read computes it again | none: text and warnings are in one answer | none: text, brief and rule are read in one row before it | none: nothing is kept in memory | none: no time is used | to be filled in review: approval of an old version | to be filled in review: a brief and text of the greatest length |
