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
