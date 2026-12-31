# At-least-once delivery, with deduplication at the provider

If the connection drops after the provider has accepted a message but before it could answer, we cannot know whether the message was sent; at that point we cannot prevent both loss and double sending on our own. We chose at-least-once because we consider it unacceptable for a message never to be sent and its state to be lost: every attempt for the same message carries the same idempotency key (campaign + person + channel, the campaign by a random UUID and not by its number), and the provider must deduplicate by this key.

## Options considered

- **At-most-once:** Not retrying when the result is uncertain. There is no double sending, but a message can be lost.
- **At-least-once without deduplication:** Every dropped connection is a possible double send.

## Consequences

- The guarantee that "the same person does not get the same message twice" rests on the provider's contract. Since we write the mock provider ourselves, this is a design decision; with a real provider that does not support idempotency keys, the guarantee does not hold.
- If the result is still unknown when the attempts run out, the message is marked "uncertain", not "failed".
