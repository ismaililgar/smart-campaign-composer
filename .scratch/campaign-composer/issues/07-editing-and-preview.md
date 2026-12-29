# 07: Streaming content, editing and preview

**What to build:** The content streams to the screen live. The marketer edits the texts, can turn a channel off, and sees before approval how the message will look for real recipients.

**Blocked by:** 05 (Content and approval)

**Status:** ready-for-agent

**Estimate:** 2.5 h, 40 min of them the user. **Actual:** -

**Must have (user, 2026-12-28):** the plainest form of the content streamed to the screen, which the case names (`docs/case.md:202`). What touches the output of the LLM or the text of a brief is critical and is worked on as in 04; the rest is done in one session.

- [ ] Every save creates a new version; a save based on an old version is rejected and a refresh is requested
- [ ] The preview is shown with 3 real recipients, including the one who gets the longest message
- [ ] Length is measured after the variables are filled with the real values of all recipients; exceeding a limit for even one person gives a blocking error
- [ ] The character count counts Turkish letters as one character
- [ ] A percentage or amount typed by hand that is not in the brief only produces a warning
- [ ] The segment cannot be edited; the screen points to changing the brief and producing a new campaign
- [ ] The text is shown as plain text; HTML does not run
- [ ] From 04: a text typed by hand that holds an API key or a card number is neither stored nor sent
- [ ] From 12, first (user, 2026-12-29): `TestARequestOnAClosedConnectionIsNotRepeated` no longer counts the look at `/readyz` as a repeated message, and `TestRetryAfterSaysHowLongTheChannelWaits` reckons from the moment the request left. Only the way of measuring changes, not what is expected; both pass under load

Streaming (from 05):

- [ ] The LLM streams JSON bound to a schema; the browser receives the SMS, subject and body field by field over SSE
- [ ] The content is stored only when the stream has ended and the whole has been validated; content cut off midway never becomes approvable

- [ ] A save whose answer was lost and that is sent again with the same text succeeds instead of saying that the version is old
