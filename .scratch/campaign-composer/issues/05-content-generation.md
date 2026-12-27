# 05: Content and approval

**What to build:** Once the segment is validated, the SMS text and the email subject and body are produced, checked by the backend and shown. The marketer approves the version they saw: the campaign is locked, the recipient list is fixed and the messages enter the queue. The content appears at once; streaming comes with 07.

**Blocked by:** 03 (From a clear brief to a segment)

**Status:** ready-for-agent

**Estimate:** 2.5 h, 50 min of them the user. **Actual:** -

- [ ] If the segment is not valid, no content call is made; the content call has no tools
- [ ] Only the variables `first_name`, `last_name` and `city` are accepted
- [ ] The limits of 160 characters for SMS, 80 for the subject and 2,000 for the body are applied; text above a limit is shown with its error
- [ ] Content with a link that is not in the brief is rejected
- [ ] If a percentage or amount is not in the brief and answers, the content is produced once more; if it still does not match, an error is shown
- [ ] The marketer can have the content produced again
- [ ] No content is produced for a channel that is turned off
- [ ] The content is JSON bound to a schema and is stored only after the whole has been validated

Approval (from 08):

- [ ] The recipient list is computed again at the moment of approval; the approval and queueing the messages are in one transaction
- [ ] Campaign + person + channel is a unique constraint in the database
- [ ] If the same approval arrives concurrently or again, it is carried out once and the first result is returned
- [ ] If the version has changed, the approval is rejected
- [ ] The length check is repeated with the real recipients at the moment of approval; it cannot be approved if a limit is exceeded
- [ ] It cannot be approved if the recipient list is empty
- [ ] No message is created on a channel for a person without permission for it
- [ ] An approved campaign cannot be changed
- [ ] The result of the approval shows the number of recipients per channel
- [ ] The mutation list is extended with the rules of this ticket and `make test-mutation` passes

Paths found by the look from outside (2026-12-27); the scope settles each, and the estimate is given again with it:

- [ ] A content call that ends after the approval, or after a newer one, changes nothing: checked in the same write
- [ ] If a campaign with the same brief is already approved, the approval needs a separate confirmation; the backend refuses it without one, also when both are approved at the same time
- [ ] If the number of recipients at the approval differs from the one the marketer saw, they are told and decide again; from which difference on is a question to the user
- [ ] "Produce again" sent twice or at the same time makes one call of the LLM; one that was cut off does not block the campaign
- [ ] An email subject with a line break or another control character is rejected

## Draft

Written at the closing of 03. Not presented to the user, nothing tried; the session of 05 checks it against the code.

| # | Question | Proposed answer |
|---|---|---|
| Q1 | From which difference in the number of recipients is the marketer asked again? | From any difference: the approval names the numbers per channel it saw, and a mismatch is refused with the new ones |
| Q2 | When are two briefs the same for the separate confirmation? | Equal after ignoring case and spaces; the same rule with other words is shown as a hint only |
| Q3 | What does the confirmation compare with? | Campaigns already approved, whatever their age; the screen shows which one and when |
| Q4 | Channel turned off: who turns it off in 05? | The marketer, on the campaign page before the approval; both are on at first. Reading it from the brief comes with 04 |
| Q5 | "Produce again" after the marketer has seen a text? | It replaces the text and raises the version; an approval of the old version is refused |
| Q6 | What does the mock write? | A fixed text per channel with the discount and the links of the brief and `{{first_name}}`; the screen says it is a mock |

**Gaps:** the exact 160 characters with Turkish letters (characters or SMS segments); a person whose name makes the text too long; what the screen shows while the recipients are queued; a campaign whose content fails twice.
