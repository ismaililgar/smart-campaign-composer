# 14: Stopping, and editing after approval

**What to build:** The marketer can stop a running send for good. Editing an approved campaign opens a new campaign.

**Blocked by:** 12 (Errors and retry), 13 (Live dashboard)

**Status:** ready-for-agent

- [ ] Before stopping, the screen says clearly that sent messages cannot be recalled and asks for confirmation
- [ ] Waiting messages become "cancelled"; no check made after the stop is recorded results in a send
- [ ] Messages on their way to the provider are closed with their real result
- [ ] Messages with an unknown result are not sent again; their state is queried
- [ ] A repeated stop has no effect; a stopped campaign cannot be resumed
- [ ] Editing an approved campaign opens a new campaign that carries the segment and texts; the first one does not change
- [ ] When the new campaign is approved, the marketer is told that recipients may get the messages of both campaigns and confirms this separately; without that confirmation the backend does not accept it either
