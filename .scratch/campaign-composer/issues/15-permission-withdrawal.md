# 15: Permission withdrawal screen

**What to build:** On a test screen a random person's permission is withdrawn, and the same screen verifies that the person gets no message.

**Blocked by:** 12 (Errors, retry and stopping), 13 (Live dashboard and metrics)

**Status:** not planned (user, 2026-12-28; `DECISIONS.md`, "Scope and order until the delivery")

**Estimate:** 1.25 h. **Actual:** -

Good to have. The behavior itself is tested in 05, 10, 12 and 16.

- [ ] The campaign and channel are chosen; the person is chosen at random. The screen says that this is a test tool
- [ ] Before approval: someone who matches the segment is chosen and the number of people drops by one; after approval the screen shows that the person is not on the recipient list
- [ ] While sending: someone whose message is waiting is chosen; the person stays on the list, their message becomes "skipped: no permission", and the screen shows that no attempt was made at the provider
- [ ] Withdrawing permission for one channel does not affect the message on the other
- [ ] When there is nobody left to choose, an understandable message appears
- [ ] There is no searching for people, editing them or giving permission back
- [ ] The mutation list is extended with the rules of this ticket and `make test-mutation` passes
- [ ] The same request to withdraw a permission, sent again or at the same time, withdraws it for one person only
