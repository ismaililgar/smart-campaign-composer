# 16: Chaos test and load measurement

**What to build:** The six rules are verified with several workers, random errors, killed workers, withdrawn permissions and stopping.

**Blocked by:** 14 (Stopping, and editing after approval), 15 (Permission withdrawal screen)

**Status:** ready-for-agent

- [ ] The six rules in `DECISIONS.md` are checked without tolerance
- [ ] The check rests on comparing the provider's records with the database, not on worker counters
- [ ] Every type of error, a worker crash, a withdrawn permission and a stop are counted as having really happened; the test fails if one is missing
- [ ] The test is shown to fail when the provider's deduplication, the permission check and the rate limit are each turned off
- [ ] `make test` runs it with a fixed seed, `make test-chaos` runs many rounds with different seeds; a seed that finds an error is printed
- [ ] A failed test is not retried automatically
- [ ] With errors turned off, the database load of the check before sending is measured; the result and the limit for real use are written to `DECISIONS.md`
