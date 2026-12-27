-- The content of a campaign, its channels, its approval and the messages that
-- the approval queues.
ALTER TABLE campaigns
    ADD COLUMN version         integer NOT NULL DEFAULT 1,
    ADD COLUMN sms_on          boolean NOT NULL DEFAULT true,
    ADD COLUMN email_on        boolean NOT NULL DEFAULT true,
    ADD COLUMN sms_text        text NOT NULL DEFAULT '',
    ADD COLUMN email_subject   text NOT NULL DEFAULT '',
    ADD COLUMN email_body      text NOT NULL DEFAULT '',
    ADD COLUMN content_attempt integer NOT NULL DEFAULT 0,
    ADD COLUMN content_ends_at timestamptz,
    ADD COLUMN content_problem text NOT NULL DEFAULT '',
    ADD COLUMN approved_at     timestamptz;

CREATE TABLE messages (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    campaign_id bigint NOT NULL REFERENCES campaigns (id),
    person_id   bigint NOT NULL REFERENCES people (id),
    channel     text NOT NULL,
    address     text NOT NULL,
    subject     text NOT NULL DEFAULT '',
    body        text NOT NULL,
    state       text NOT NULL DEFAULT 'queued',
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- An approved campaign is what the marketer approved, for good: also for the
-- owner of the tables.
CREATE FUNCTION refuse_approved_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'campaign % is approved', OLD.id;
END $$;

CREATE TRIGGER campaigns_approved_is_final BEFORE UPDATE OR DELETE ON campaigns
    FOR EACH ROW WHEN (OLD.approved_at IS NOT NULL) EXECUTE FUNCTION refuse_approved_change();

GRANT UPDATE (version, sms_on, email_on, sms_text, email_subject, email_body, content_attempt, content_ends_at,
    content_problem, approved_at) ON campaigns TO campaign_app;
-- The app queues messages; it changes and deletes none.
GRANT SELECT, INSERT ON messages TO campaign_app;
