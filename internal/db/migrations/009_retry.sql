-- Errors and retry: a message can wait between two attempts, a channel after a
-- 429.

ALTER TABLE messages ADD COLUMN waiting boolean NOT NULL DEFAULT false; -- between two attempts

GRANT UPDATE (waiting) ON messages TO campaign_worker;

-- What an attempt can end with: of a send, or of a question to the provider.
ALTER TABLE attempts
    DROP CONSTRAINT attempts_outcome,
    ADD CONSTRAINT attempts_outcome CHECK (outcome IN ('accepted', 'refused', 'rate_limited', 'no_permission',
        'unknown', 'unavailable', 'not_sent', 'found', 'no_record', 'no_answer'));

-- A 429 makes the channel wait, for all workers.
ALTER TABLE send_slots
    ADD COLUMN blocked_at    timestamptz, -- when the wait began
    ADD COLUMN blocked_until timestamptz; -- no slot before this

GRANT UPDATE (blocked_at, blocked_until) ON send_slots TO campaign_worker;

-- The stops of the campaigns.
CREATE TABLE campaign_stops (
    campaign_id bigint NOT NULL REFERENCES campaigns (id),
    stopped_at  timestamptz NOT NULL DEFAULT now()
);
