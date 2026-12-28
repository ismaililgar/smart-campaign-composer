-- Sending: the queue on the messages, the records of the attempts, the time slots
-- of the channels and the role of the worker. What was approved stays.

-- Part of the idempotency key. The numbers of the campaigns can start over while
-- the provider keeps its keys. The app has no right to set or change it.
ALTER TABLE campaigns ADD COLUMN send_key uuid NOT NULL UNIQUE DEFAULT gen_random_uuid();

ALTER TABLE messages
    ADD COLUMN attempt integer NOT NULL DEFAULT 0,
    ADD COLUMN next_at timestamptz, -- not to be taken before this
    ADD COLUMN reason  text NOT NULL DEFAULT '',
    DROP CONSTRAINT messages_state,
    ADD CONSTRAINT messages_state
        CHECK (state IN ('queued', 'sending', 'sent', 'failed', 'skipped', 'uncertain'));

-- Messages that are not final, in the order they were queued.
CREATE INDEX messages_due ON messages (channel, id) WHERE state IN ('queued', 'sending');

CREATE TABLE attempts (
    message_id bigint NOT NULL REFERENCES messages (id),
    number     integer NOT NULL,
    leased_at  timestamptz NOT NULL,
    sent_at    timestamptz,
    ended_at   timestamptz,
    outcome    text, -- none: the message may have been sent
    reason     text NOT NULL DEFAULT '',
    PRIMARY KEY (message_id, number),
    CONSTRAINT attempts_outcome
        CHECK (outcome IN ('accepted', 'refused', 'rate_limited', 'no_permission', 'unknown'))
);

-- The next free time of each channel.
CREATE TABLE send_slots (
    channel text PRIMARY KEY CHECK (channel IN ('sms', 'email')),
    next_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO send_slots (channel) VALUES ('sms'), ('email');

-- The app queues the content of a message; where it stands is not for it to say.
REVOKE INSERT ON messages FROM campaign_app;
GRANT INSERT (campaign_id, person_id, channel, address, subject, body) ON messages TO campaign_app;

-- The following hold for the owner of the tables as well.

-- All of a message but its place in the queue is what was approved.
CREATE FUNCTION guard_message() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF ROW(NEW.id, NEW.campaign_id, NEW.person_id, NEW.channel, NEW.address, NEW.subject, NEW.body, NEW.created_at)
        IS DISTINCT FROM
        ROW(OLD.id, OLD.campaign_id, OLD.person_id, OLD.channel, OLD.address, OLD.subject, OLD.body, OLD.created_at)
    THEN
        RAISE EXCEPTION 'the content of message % is final', OLD.id;
    END IF;
    -- queued to sending, sending to a final state, and a final state for good.
    IF NEW.state <> OLD.state AND NOT (OLD.state = 'queued' AND NEW.state = 'sending'
        OR OLD.state = 'sending' AND NEW.state IN ('sent', 'failed', 'skipped', 'uncertain'))
    THEN
        RAISE EXCEPTION 'message % cannot go from % to %', OLD.id, OLD.state, NEW.state;
    END IF;
    RETURN NEW;
END $$;

CREATE TRIGGER messages_guard BEFORE UPDATE ON messages
    FOR EACH ROW EXECUTE FUNCTION guard_message();

CREATE FUNCTION refuse_message_removal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    -- An empty table may be emptied: a fresh installation and the tests do.
    IF TG_OP = 'TRUNCATE' AND NOT EXISTS (SELECT FROM messages) THEN
        RETURN NULL;
    END IF;
    RAISE EXCEPTION 'messages are not removed';
END $$;

CREATE TRIGGER messages_no_delete BEFORE DELETE ON messages
    FOR EACH ROW EXECUTE FUNCTION refuse_message_removal();
CREATE TRIGGER messages_no_truncate BEFORE TRUNCATE ON messages
    FOR EACH STATEMENT EXECUTE FUNCTION refuse_message_removal();

-- Nothing is added to an approved campaign. Once per statement: an approval adds
-- thousands of messages in one.
CREATE FUNCTION refuse_message_for_approved() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    approved bigint;
BEGIN
    -- The lock waits for an approval that is not committed yet. The next
    -- statement then sees what it committed.
    PERFORM FROM campaigns WHERE id IN (SELECT campaign_id FROM added) FOR SHARE;
    SELECT id INTO approved FROM campaigns
        WHERE id IN (SELECT campaign_id FROM added) AND approved_at IS NOT NULL LIMIT 1;
    IF FOUND THEN
        RAISE EXCEPTION 'campaign % is approved', approved;
    END IF;
    RETURN NULL;
END $$;

CREATE TRIGGER messages_not_added_after_approval AFTER INSERT ON messages
    REFERENCING NEW TABLE AS added
    FOR EACH STATEMENT EXECUTE FUNCTION refuse_message_for_approved();

-- The role of the worker: it reads what it sends and to whom, and changes only
-- the queue. Made like the role of the app; api gives it its password.
DO $$
BEGIN
    CREATE ROLE campaign_worker NOLOGIN;
EXCEPTION WHEN duplicate_object OR unique_violation THEN NULL;
END $$;

GRANT SELECT ON people, campaigns, messages TO campaign_worker;
GRANT UPDATE (state, attempt, next_at, reason) ON messages TO campaign_worker;
GRANT SELECT, INSERT, UPDATE (sent_at, ended_at, outcome, reason) ON attempts TO campaign_worker;
GRANT SELECT, UPDATE (next_at) ON send_slots TO campaign_worker;
