# 09: Mock provider

**What to build:** A separate service that imitates the SMS and email service, deduplicates and produces realistic errors comes with `docker compose up`.

**Blocked by:** 01 (Skeleton), 21 (Database role, seed switch and audit)

**Status:** ready-for-agent

**Estimate:** 1 h, 25 min of them the user. **Actual:** -

- [ ] The idempotency key is required; check and record are one atomic step. Even if the same key arrives concurrently, a single message is delivered and the first result is returned
- [ ] The same key with different content is rejected
- [ ] The key records are in their own separate database and are not lost on restart
- [ ] The state can be queried by key
- [ ] The limit of 100/s per channel is applied, with 429 above it; every request received is recorded with its time
- [ ] `Retry-After` comes both in seconds and as an HTTP date
- [ ] The rates of temporary error, permanent error, delay, random 429 and "accepted but the connection dropped" are set with environment variables; the defaults are the same as in `DECISIONS.md`
- [ ] Tests can choose the error they want, without randomness

## Draft

Written while ticket 05 was in its last review. Not presented to the user, nothing tried. The session of 09 checks it against the code.

**Gaps**

- The interface of the provider is written nowhere: paths, fields, answers. 10 and 12 build on it.
- "The same key with different content" needs a definition of content: channel, address, subject and body.
- "Accepted but the connection dropped" has to store the acceptance first and drop the connection afterwards; the same key must then give the first result.
- What an error does with the key is open: after a temporary error the same key has to be tried again, after a permanent one the answer has to stay the same.
- The provider's 100/s counts requests, repeated keys included; how the window is measured decides whether a worker at exactly 100/s is refused.
- Its database is separate, but one PostgreSQL server is planned: a second database with a role of its own, or a second container.
- No delay may hold a lock or a transaction: 05 showed that a silent connection keeps its locks until the database ends it (`idle_in_transaction_session_timeout`, `internal/db/app.go`).

**Questions, with proposed answers**

| # | Question | Proposal |
|---|---|---|
| P1 | Where are the keys kept? | A second database on the same server, with a role that sees nothing of the app |
| P2 | Which errors store the key? | Accepted and permanently refused ones; temporary errors and 429 do not |
| P3 | How is the limit measured? | Any window of 1 second, over the times of the requests received |
| P4 | How does a test choose an error? | By a header that the provider accepts only if an environment variable allows it |
| P5 | Can the marketer reach the provider? | No published port; the records are read by the tests and by `docker compose exec` |
