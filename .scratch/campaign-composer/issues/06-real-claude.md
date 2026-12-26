# 06: Connecting the real Claude

**What to build:** With an API key the same flow runs with Claude Sonnet 5.6 instead of the mock; Claude's errors are visible to the marketer.

**Blocked by:** 04 (Clarification, defaults and unsupported conditions), 05 (Content generation)

**Status:** ready-for-agent

- [ ] The official Go SDK is used; the key is read from `ANTHROPIC_API_KEY` and the model from `ANTHROPIC_MODEL`
- [ ] Without a key the mock runs, with a key Claude runs; when Claude gives an error there is no fallback to the mock, and the error and "try again" are shown
- [ ] Responses that are cut off, refused (`refusal`), stopped by the token limit or do not match the schema count as errors; tool calls in them are not run
- [ ] For temporary errors the SDK's own retry is used
- [ ] The key is not written to logs, error messages or API responses
- [ ] The token usage of every call is recorded
- [ ] The types of error are tested with fake HTTP responses, without a real key
- [ ] The example briefs are tried with the real API; the output and the measured cost are kept as evidence
