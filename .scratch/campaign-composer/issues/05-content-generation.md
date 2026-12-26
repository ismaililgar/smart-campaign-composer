# 05: Content generation

**What to build:** Once the segment is validated, the SMS text and the email subject and body stream to the screen live and are checked by the backend.

**Blocked by:** 03 (From a clear brief to a segment)

**Status:** ready-for-agent

- [ ] The LLM streams JSON bound to a schema; the browser receives the SMS, subject and body field by field over SSE
- [ ] The content is stored only when the stream has ended and the whole has been validated; content cut off midway never becomes approvable
- [ ] If the segment is not valid, no content call is made; the content call has no tools
- [ ] Only the variables `first_name`, `last_name` and `city` are accepted
- [ ] The limits of 160 characters for SMS, 80 for the subject and 2,000 for the body are applied; text above a limit is shown with its error
- [ ] Content with a link that is not in the brief is rejected
- [ ] If a percentage or amount is not in the brief and answers, the content is produced once more; if it still does not match, an error is shown
- [ ] The marketer can have the content produced again
- [ ] No content is produced for a channel that is turned off
