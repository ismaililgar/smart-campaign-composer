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
