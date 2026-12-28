-- Errors and retry: a message can wait between two attempts.

ALTER TABLE messages ADD COLUMN waiting boolean NOT NULL DEFAULT false; -- between two attempts

GRANT UPDATE (waiting) ON messages TO campaign_worker;
