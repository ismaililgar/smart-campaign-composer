# 10: Sending within the rate limit

**What to build:** Two workers send the messages of the approved campaign; even if a worker crashes, every message is completed and reaches the person once. However many workers run, the provider receives no more than 100 requests per second on a channel.

**Blocked by:** 05 (Content and approval), 09 (Mock provider)

**Status:** ready-for-agent

**Estimate:** 3 h, 60 min of them the user. **Actual:** -

- [ ] 2 workers run in compose; they cannot lease the same message at the same time
- [ ] The lease is 60 seconds and the provider timeout 10 seconds; no transaction is open while waiting for the provider's answer
- [ ] Permission and campaign state are read right before every attempt; without permission the message becomes "skipped: no permission" and the provider is not called
- [ ] Every attempt for the same message carries the same idempotency key and the same content
- [ ] The key of a message is never used again for another campaign, also after the numbers of the campaigns start over (tables emptied, an older copy of the database put back) while the provider keeps its keys. Seen on 2026-12-28: after `TRUNCATE campaigns RESTART IDENTITY CASCADE` the next campaign is number 1 again. Question for the scope: what is added to campaign + person + channel
- [ ] Messages of an approved campaign cannot be deleted or emptied, and their text and address cannot be changed, also by the owner of the tables (tried in the review of 05: all of it succeeds today)
- [ ] One attempt is one request at the provider: the HTTP client of the worker repeats nothing by itself, also when the connection drops (path 13 of 09)
- [ ] The message of a worker that crashes before sending or after the provider's answer is completed by the other; the provider records a single delivery
- [ ] The late result of a worker whose lease has expired is not written
- [ ] Every attempt is recorded with its time, result and reason
- [ ] On a shutdown signal the worker takes no new work and finishes what it has
- [ ] When all messages have reached a final state, the campaign is completed
- [ ] Until 12 brings the retry, compose runs the provider without random errors

Rate limit (from 11):

- [ ] Every attempt, retries included, takes a time slot from the channel's single row in the database
- [ ] The SMS and email limits are independent of each other
- [ ] With 1, 2 and 4 workers, no 1-second window in the provider's records exceeds 100
- [ ] A worker that misses its slot takes a new one; accumulated slots do not cause a burst
- [ ] Adding and killing workers during the test does not break the limit
- [ ] The slot interval is chosen by measurement; the value, the measurement and the speed reached are written to `DECISIONS.md`
- [ ] The mutation list is extended with the rules of this ticket and `make test-mutation` passes
- [ ] The tests of the worker, with several workers at once, run under the race detector of `make test` (on since 03); a race planted in the worker makes them fail (user: a message to the wrong people is a very big problem)
- [ ] With several campaigns sent at the same time by several workers, every person gets the text of a campaign they were a recipient of, with their own name and address, and nobody else gets anything

## Comments

- **2026-12-28, for the extension of the mutation list.** Two faults share the name "an SMS of 161 characters": `tools/mutation/list_content.go:79` and `list_provider.go:94`. `caught.tsv` goes by the name, so the known test of one replaces that of the other and all tests of the package run. The result is right, it only takes longer. Rename the one of the provider, for example "the provider takes an SMS of 161 characters". Asked for by the user.
