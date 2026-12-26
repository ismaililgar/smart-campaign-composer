# 08: Approval

**What to build:** The marketer approves the version they saw. The campaign is locked, the recipient list is fixed and the messages enter the queue.

**Blocked by:** 07 (Editing and preview)

**Status:** ready-for-agent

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
