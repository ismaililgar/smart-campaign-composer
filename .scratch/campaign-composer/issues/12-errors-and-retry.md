# 12: Errors and retry

**What to build:** When the provider gives an error, each message is retried in the way that suits the error or closed with its reason; no message is left hanging.

**Blocked by:** 11 (Central rate limit)

**Status:** ready-for-agent

- [ ] On 429, `Retry-After` is applied in both formats and all workers of that channel wait; the other channel is not affected
- [ ] A missing or malformed `Retry-After` falls back to a safe default wait
- [ ] 5xx, timeouts and dropped connections are retried with a growing wait and random jitter: from 2 seconds to at most 5 minutes
- [ ] The time of the next attempt is in the database; the worker sends other messages meanwhile, and a restart does not lose it
- [ ] Other 4xx are not retried; the message becomes "failed" with its reason
- [ ] Attempts end 1 hour after the first one; nothing exceeds this, 429 included
- [ ] A message that was accepted but whose connection dropped is retried, and the provider records a single delivery
- [ ] If permission is withdrawn for a message with an unknown result, it is not sent again; its state is queried. If accepted it becomes "sent", without a record "skipped", without an answer "uncertain"
- [ ] A message with an unknown result whose retry time has run out is also queried before it is closed
- [ ] The mutation list is extended with the rules of this ticket and `make test-mutation` passes
