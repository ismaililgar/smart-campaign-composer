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

-- A campaign can be stopped. A message that was not sent then ends as cancelled.
ALTER TABLE messages
    DROP CONSTRAINT messages_state,
    ADD CONSTRAINT messages_state
        CHECK (state IN ('queued', 'sending', 'sent', 'failed', 'skipped', 'uncertain', 'cancelled'));

CREATE OR REPLACE FUNCTION guard_message() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF ROW(NEW.id, NEW.campaign_id, NEW.person_id, NEW.channel, NEW.address, NEW.subject, NEW.body, NEW.created_at)
        IS DISTINCT FROM
        ROW(OLD.id, OLD.campaign_id, OLD.person_id, OLD.channel, OLD.address, OLD.subject, OLD.body, OLD.created_at)
    THEN
        RAISE EXCEPTION 'the content of message % is final', OLD.id;
    END IF;
    -- queued to sending, sending to a final state, queued to cancelled, and a
    -- final state for good.
    IF NEW.state <> OLD.state AND NOT (OLD.state = 'queued' AND NEW.state IN ('sending', 'cancelled')
        OR OLD.state = 'sending' AND NEW.state IN ('sent', 'failed', 'skipped', 'uncertain', 'cancelled'))
    THEN
        RAISE EXCEPTION 'message % cannot go from % to %', OLD.id, OLD.state, NEW.state;
    END IF;
    RETURN NEW;
END $$;

-- The stops of the campaigns: one for a campaign, added and never changed.
CREATE TABLE campaign_stops (
    campaign_id bigint PRIMARY KEY REFERENCES campaigns (id),
    stopped_at  timestamptz NOT NULL DEFAULT now()
);

GRANT SELECT, INSERT ON campaign_stops TO campaign_app;
GRANT SELECT ON campaign_stops TO campaign_worker;

-- The following hold for the owner of the tables as well.

-- What is not approved has nothing to stop, and could still get messages.
CREATE FUNCTION refuse_stop_of_unapproved() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS (SELECT FROM campaigns WHERE id = NEW.campaign_id AND approved_at IS NOT NULL) THEN
        RAISE EXCEPTION 'campaign % is not approved', NEW.campaign_id;
    END IF;
    RETURN NEW;
END $$;

CREATE TRIGGER campaign_stops_of_approved BEFORE INSERT ON campaign_stops
    FOR EACH ROW EXECUTE FUNCTION refuse_stop_of_unapproved();

-- In the transaction of the stop, what is queued is cancelled and what waits is
-- due. The app may not change messages, so this runs as the owner. What is being
-- sent is never cancelled here: the request may have arrived, and only the
-- worker that holds it can tell.
CREATE FUNCTION apply_stop() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    UPDATE public.messages SET
        state = CASE WHEN state = 'queued' THEN 'cancelled' ELSE state END,
        reason = CASE WHEN state = 'queued' THEN 'stopped' ELSE reason END,
        next_at = CASE WHEN state = 'sending' THEN clock_timestamp() ELSE next_at END
    WHERE campaign_id = NEW.campaign_id AND (state = 'queued' OR state = 'sending' AND waiting);
    RETURN NULL;
END $$;

CREATE TRIGGER campaign_stops_apply AFTER INSERT ON campaign_stops
    FOR EACH ROW EXECUTE FUNCTION apply_stop();

CREATE FUNCTION refuse_stop_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    -- An empty table may be emptied, as that of the messages.
    IF TG_OP = 'TRUNCATE' AND NOT EXISTS (SELECT FROM campaign_stops) THEN
        RETURN NULL;
    END IF;
    RAISE EXCEPTION 'a stop cannot be changed or removed';
END $$;

CREATE TRIGGER campaign_stops_are_final BEFORE UPDATE OR DELETE ON campaign_stops
    FOR EACH ROW EXECUTE FUNCTION refuse_stop_change();
CREATE TRIGGER campaign_stops_no_truncate BEFORE TRUNCATE ON campaign_stops
    FOR EACH STATEMENT EXECUTE FUNCTION refuse_stop_change();
