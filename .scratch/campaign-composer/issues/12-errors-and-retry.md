# 12: Errors, retry and stopping

**What to build:** When the provider gives an error, each message is retried in the way that suits the error or closed with its reason; no message is left hanging. The marketer can stop a running send for good.

**Blocked by:** 10 (Sending within the rate limit)

**Status:** ready-for-agent

**Estimate:** 4 h, 80 min of them the user (2.5 h and the 1.5 h of 16). **Actual:** -

**Way of working (user, 2026-12-28): critical, not to be forgotten or cut.** Tests by one subagent and code by another, planted faults and the blind check stay, whatever is made leaner elsewhere.

- [ ] On 429, `Retry-After` is applied in both formats and all workers of that channel wait; the other channel is not affected
- [ ] The wait of a `Retry-After` date is the date minus the `Date` header of the same answer, never less than 1 s, so that a clock of the worker that differs from the one of the provider does not matter. Tested with a worker clock an hour ahead and an hour behind. Without a usable `Date` header the clock of the worker is used, with the same 1 s at least
- [ ] A missing or malformed `Retry-After` falls back to a safe default wait
- [ ] 5xx, timeouts and dropped connections are retried with a growing wait and random jitter: from 2 seconds to at most 5 minutes
- [ ] The time of the next attempt is in the database; the worker sends other messages meanwhile, and a restart does not lose it
- [ ] Other 4xx are not retried; the message becomes "failed" with its reason
- [ ] Attempts end 1 hour after the first one; nothing exceeds this, 429 included
- [ ] A message that was accepted but whose connection dropped is retried, and the provider records a single delivery
- [ ] If permission is withdrawn for a message with an unknown result, it is not sent again; its state is queried. If accepted it becomes "sent", without a record "skipped", without an answer "uncertain"
- [ ] A message with an unknown result whose retry time has run out is also queried before it is closed
- [ ] The state of a message is queried only when no request for it can still be on its way (path 4 of 09): no earlier than 10 s after the attempt was sent, also when the connection dropped at once or another worker took the message over. Tried in 09: asked after 1 s the provider says "no record" and delivers later
- [ ] A message that 10 would close as "uncertain" is first asked for at the provider, and one that is tried without end in 10 ends after the hour (paths 9 and 10 of 10)
- [ ] After the provider stood still for a second, what it refused with a 429 is sent within seconds, not at the end of the lease (path 13 of 10: 60 of 1,060)
- [ ] Compose runs the provider with the default error rates of `DECISIONS.md` again

Stopping (from 14):

- [ ] Before stopping, the screen says clearly that sent messages cannot be recalled and asks for confirmation
- [ ] Waiting messages become "cancelled"; no check made after the stop is recorded results in a send
- [ ] Messages on their way to the provider are closed with their real result
- [ ] Messages with an unknown result are not sent again; their state is queried
- [ ] A repeated stop has no effect; a stopped campaign cannot be resumed
- [ ] The mutation list is extended with the rules of this ticket and `make test-mutation` passes

From 16, the chaos test (merged on 2026-12-28). It is never cut:

- [ ] The six rules in `DECISIONS.md` are checked without tolerance
- [ ] The outcomes are read in their widest wording: messages delivered in a second are counted, not only requests let through (117 against 100 in the review of 09)
- [ ] The check rests on comparing the provider's records with the database, not on worker counters
- [ ] Every type of error, a worker crash, a withdrawn permission and a stop are counted as having really happened; the test fails if one is missing
- [ ] The test is shown to fail when the provider's deduplication, the permission check and the rate limit are each turned off
- [ ] `make test` runs it with a fixed seed, `make test-chaos` runs many rounds with different seeds; a seed that finds an error is printed
- [ ] A failed test is not retried automatically
- [ ] The test starts at the brief: the same brief request and the same approval are repeated, also at the same time, and each person still gets one message per channel

## After Wednesday

Edge cases of critical topics that may wait until the limit of the plan starts again (user, 2026-12-29).

- [ ] From 10: something on the way cuts connections one by one, keeps the requests and passes them on together: a hole. Three cut every 2 s for 14 s, 21 kept: 109 arrived in a second. Up to 4 for every look of about 1.6 s are not counted
- [ ] From 10: the clock of the database jumps forward by more than 60 s while given-up requests are counted: the count ends at once (tested), and what arrives then is not counted. Whether more than 100 messages, not only requests, can arrive is `UNTRIED: possible hole`
