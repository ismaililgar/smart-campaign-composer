# 06: The real Claude and the eval

**What to build:** With an API key the same flow runs with Claude Sonnet 5.6 instead of the mock; Claude's errors are visible to the marketer. `make eval` measures the accuracy of segments, behavior and content with 25 briefs and produces a readable report.

**Blocked by:** 04 (Clarification, defaults and unsupported conditions), 07 (Streaming content, editing and preview)

**Status:** ready-for-agent

**Estimate:** 2.5 h, 40 min of them the user. **Actual:** -

- [ ] The official Go SDK is used; the key is read from `ANTHROPIC_API_KEY` and the model from `ANTHROPIC_MODEL`
- [ ] Without a key the mock runs, with a key Claude runs; when Claude gives an error there is no fallback to the mock, and the error and "try again" are shown
- [ ] Responses that are cut off, refused (`refusal`), stopped by the token limit or do not match the schema count as errors; tool calls in them are not run
- [ ] `max_tokens` of every request is `Request.MaxTokens` (8,000, set in 07; user, 2026-12-29). It holds the thinking of Sonnet 5.6 too, which cannot be turned off. The tokens of the real answers are measured against it, and the number and the effort are set from that
- [ ] When the context of a call ends, the stream to Claude is closed: 07 stops an answer that is too long that way, so that no more is written and paid for
- [ ] For temporary errors the SDK's own retry is used
- [ ] The key is not written to logs, error messages or API responses
- [ ] The token usage of every call is recorded
- [ ] The types of error are tested with fake HTTP responses, without a real key
- [ ] The example briefs are tried with the real API; the output and the measured cost are kept as evidence
- [ ] At most 5 segments are prepared at the same time; a brief above that is refused with an understandable text before it is stored

Recordings of real answers for the mock and the tests: see the note in `04-clarification.md`.

Eval (from 17):

- [ ] The briefs include clear, nested, ambiguous, contradictory, unsupported and injection examples
- [ ] A segment is compared by the people it selects in a special set of people with boundary cases
- [ ] Behavior is measured: did it ask, did it stop, did it report the default, did it resist injection
- [ ] Content is measured: limits, discount rate, invented code or link
- [ ] The numbers of real texts that are refused or warned about are counted, right and wrong; the text checks (05, 23) change only for a case seen there. The mock is improved from the real answers too (user, 2026-12-28)
- [ ] From 04: it is counted how often Claude asks for a secret in an option, and how often a right text is refused because its number stood only in an option
- [ ] The report shows the result per category, the failed examples, the model, date, tokens and cost
- [ ] Without a key it runs with the mock, and the report says that it does not measure Claude
- [ ] The estimated cost is shown before running; total spending on the real API does not exceed $15
- [ ] The real result is kept as it is, even below the target (target: 100% on injection, at least 90% overall)

## After Wednesday

Added by the user at the approval of 07 (2026-12-29).

- [ ] The outputs of the eval with Claude Sonnet 5.6 and with Claude Haiku are kept, one beside the other. The user said "Haiku" without a version; the AI took the current one, `claude-haiku-5-5`. Both runs count towards the $15
