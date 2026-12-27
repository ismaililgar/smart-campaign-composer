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
