-- Errors and retry: a message can wait between two attempts, a channel after a
-- 429.

ALTER TABLE messages ADD COLUMN waiting boolean NOT NULL DEFAULT false; -- between two attempts

GRANT UPDATE (waiting) ON messages TO campaign_worker;

-- A 429 makes the channel wait, for all workers.
ALTER TABLE send_slots
    ADD COLUMN blocked_at    timestamptz, -- when the wait began
    ADD COLUMN blocked_until timestamptz; -- no slot before this

GRANT UPDATE (blocked_at, blocked_until) ON send_slots TO campaign_worker;
