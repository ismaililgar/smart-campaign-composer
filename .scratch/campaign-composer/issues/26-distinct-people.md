# 26: The total of the people is named for what it counts

**What to build:** The table of selected and reachable people says that its last column counts different people, not messages.

**Blocked by:** nothing

**Status:** ready-for-agent

**Estimate:** 30 min, 5 of them the user.

- [ ] The last column is headed "Farklı kişi" and a note under the table says that a person with messages on both channels counts once
- [ ] The numbers and the table of the sending stay as they are

## Test scope

**Status:** approved by the user (2027-01-01), with the label and the note as proposed.

| # | Case | Expected | Basis |
|---|---|---|---|
| 1 | The page of a campaign that is not approved | Header "Farklı kişi", the same numbers, the note "İki kanaldan da mesaj alacak kişi bir kez sayılır." | Criteria 1, 2 |

The change of the header is a change of one existing test line, which followed "Toplam".

## Comments

- 2027-01-01: The user looked at the numbers of the brief of the case, 203 SMS, 183 email, 269 "Toplam", and took the total for wrong. The AI checked the database: 117 people are in both channels, 203 + 183 - 117 = 269, so the number is right and the word misleads; "Toplam" in the table of the sending counts messages. The AI proposed the label "Farklı kişi" and the note; the user agreed and asked that nothing else break.
