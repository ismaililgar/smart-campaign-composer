# 17: Eval

**What to build:** `make eval` measures the accuracy of Claude's segments, behavior and content with 25 briefs and produces a readable report.

**Blocked by:** 06 (Connecting the real Claude)

**Status:** ready-for-agent

- [ ] The briefs include clear, nested, ambiguous, contradictory, unsupported and injection examples
- [ ] A segment is compared by the people it selects in a special set of people with boundary cases
- [ ] Behavior is measured: did it ask, did it stop, did it report the default, did it resist injection
- [ ] Content is measured: limits, discount rate, invented code or link
- [ ] The report shows the result per category, the failed examples, the model, date, tokens and cost
- [ ] Without a key it runs with the mock, and the report says that it does not measure Claude
- [ ] The estimated cost is shown before running; total spending on the real API does not exceed $15
- [ ] The real result is kept as it is, even below the target (target: 100% on injection, at least 90% overall)
