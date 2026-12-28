# 16: Chaos test

**What to build:** The six rules are verified with several workers, random errors, killed workers, withdrawn permissions and stopping.

**Blocked by:** 12 (Errors, retry and stopping)

**Status:** ready-for-agent

**Estimate:** 1.5 h, 30 min of them the user. **Actual:** -

- [ ] The six rules in `DECISIONS.md` are checked without tolerance
- [ ] The outcomes are read in their widest wording: messages delivered in a second are counted, not only requests let through (117 against 100 in the review of 09)
- [ ] The check rests on comparing the provider's records with the database, not on worker counters
- [ ] Every type of error, a worker crash, a withdrawn permission and a stop are counted as having really happened; the test fails if one is missing
- [ ] The test is shown to fail when the provider's deduplication, the permission check and the rate limit are each turned off
- [ ] `make test` runs it with a fixed seed, `make test-chaos` runs many rounds with different seeds; a seed that finds an error is printed
- [ ] A failed test is not retried automatically
- [ ] The test starts at the brief: the same brief request and the same approval are repeated, also at the same time, and each person still gets one message per channel
