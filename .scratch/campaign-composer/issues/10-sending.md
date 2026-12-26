# 10: Sending

**What to build:** Two workers send the messages of the approved campaign; even if a worker crashes, every message is completed and reaches the person once.

**Blocked by:** 08 (Approval), 09 (Mock provider)

**Status:** ready-for-agent

- [ ] 2 workers run in compose; they cannot lease the same message at the same time
- [ ] The lease is 60 seconds and the provider timeout 10 seconds; no transaction is open while waiting for the provider's answer
- [ ] Permission and campaign state are read right before every attempt; without permission the message becomes "skipped: no permission" and the provider is not called
- [ ] Every attempt for the same message carries the same idempotency key and the same content
- [ ] The message of a worker that crashes before sending or after the provider's answer is completed by the other; the provider records a single delivery
- [ ] The late result of a worker whose lease has expired is not written
- [ ] Every attempt is recorded with its time, result and reason
- [ ] On a shutdown signal the worker takes no new work and finishes what it has
- [ ] When all messages have reached a final state, the campaign is completed
- [ ] The mutation list is extended with the rules of this ticket and `make test-mutation` passes
