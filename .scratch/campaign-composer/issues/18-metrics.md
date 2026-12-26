# 18: Metrics

**What to build:** `/metrics` shows the total of all workers in Prometheus format.

**Blocked by:** 12 (Errors and retry)

**Status:** ready-for-agent

- [ ] The message totals by state and channel, the retry and 429 totals and the queue length are read from the database
- [ ] The totals stay correct even if a worker restarts
- [ ] The duration of provider and Claude calls is visible
- [ ] Labels contain no personal data and no value that grows without limit per campaign
- [ ] The output is tested to conform to the Prometheus format
