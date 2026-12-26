# 11: Central rate limit

**What to build:** However many workers run, the provider receives no more than 100 requests per second on a channel.

**Blocked by:** 10 (Sending)

**Status:** ready-for-agent

- [ ] Every attempt, retries included, takes a time slot from the channel's single row in the database
- [ ] The SMS and email limits are independent of each other
- [ ] With 1, 2 and 4 workers, no 1-second window in the provider's records exceeds 100
- [ ] A worker that misses its slot takes a new one; accumulated slots do not cause a burst
- [ ] Adding and killing workers during the test does not break the limit
- [ ] The slot interval is chosen by measurement; the value, the measurement and the speed reached are written to `DECISIONS.md`
- [ ] The mutation list is extended with the rules of this ticket and `make test-mutation` passes
