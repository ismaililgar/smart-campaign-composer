# 23: Words that are also numbers

**What to build:** The marketer is warned when a number in the text comes only from a word of the brief that may be no number, as "altı" in "500 TL altı".

**Blocked by:** 05 (Content and approval), 09 (so that branches do not run beside each other)

**Status:** ready-for-agent; before 10, decided by the user on 2026-12-28

**Estimate:** 40 min, 10 of them the user. **Actual:** -

- [ ] A number without a unit in the text, in digits, whose only source in the brief is a word without a unit, gives a warning that names it
- [ ] What the text may hold stays as it is: "iki halı" and "2 halı" are accepted; with %, TL or a unit nothing changes
- [ ] No warning if the brief has the number in digits as well

## Draft

Seen in the review of 05: 7 of 19 texts pass for "500 TL altı", "yüz bakım", "kırk yılda bir" and "bin kere", all without a unit. UNTRIED: how many honest texts such a warning would hit ("iki halı" in the brief, "2 halı" in the text is right). To be tried on the 220 honest texts of 05 before it is presented. Alternative to try beside it: warn only when the next word differs ("altı alışveriş" against "6 ürün"), so that "2 halı" gives none.
