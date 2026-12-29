-- Questions to the marketer with their answers, and what a brief says about the
-- texts itself.

ALTER TABLE campaigns
    DROP CONSTRAINT campaigns_state_check,
    ADD CONSTRAINT campaigns_state_check CHECK (state IN
        ('preparing', 'ready', 'question', 'unsupported', 'not_recognized', 'failed', 'rewrite')),
    -- A round waits for its answers. On the row itself, so that a claim that had
    -- to wait for the row sees it.
    ADD COLUMN unanswered      boolean NOT NULL DEFAULT false,
    ADD COLUMN channels_stated boolean NOT NULL DEFAULT false, -- false: the default
    ADD COLUMN turkish_stated  boolean NOT NULL DEFAULT false,
    ADD COLUMN tone            text NOT NULL DEFAULT '';       -- words of the brief

GRANT UPDATE (unanswered, channels_stated, turkish_stated, tone) ON campaigns TO campaign_app;

CREATE TABLE clarifications (
    campaign_id bigint NOT NULL REFERENCES campaigns (id),
    round       integer NOT NULL,
    questions   jsonb NOT NULL, -- as they were shown
    answers     jsonb,
    answered_at timestamptz,
    PRIMARY KEY (campaign_id, round),
    CONSTRAINT clarifications_rounds CHECK (round IN (1, 2)),
    CONSTRAINT clarifications_answered CHECK ((answers IS NULL) = (answered_at IS NULL))
);

-- The app asks and stores the answer; it changes no question.
GRANT SELECT, INSERT (campaign_id, round, questions), UPDATE (answers, answered_at)
    ON clarifications TO campaign_app;

-- A question, and an answer once given, are kept for good: also for the owner of
-- the tables.
CREATE FUNCTION guard_clarification() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.answers IS NOT NULL
        OR ROW(NEW.campaign_id, NEW.round, NEW.questions)
            IS DISTINCT FROM ROW(OLD.campaign_id, OLD.round, OLD.questions)
    THEN
        RAISE EXCEPTION 'round % of campaign % cannot be changed', OLD.round, OLD.campaign_id;
    END IF;
    RETURN NEW;
END $$;

CREATE TRIGGER clarifications_are_final BEFORE UPDATE ON clarifications
    FOR EACH ROW EXECUTE FUNCTION guard_clarification();

CREATE FUNCTION refuse_clarification_removal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    -- An empty table may be emptied, as that of the messages.
    IF TG_OP = 'TRUNCATE' AND NOT EXISTS (SELECT FROM clarifications) THEN
        RETURN NULL;
    END IF;
    RAISE EXCEPTION 'a question cannot be removed';
END $$;

CREATE TRIGGER clarifications_stay BEFORE DELETE ON clarifications
    FOR EACH ROW EXECUTE FUNCTION refuse_clarification_removal();
CREATE TRIGGER clarifications_no_truncate BEFORE TRUNCATE ON clarifications
    FOR EACH STATEMENT EXECUTE FUNCTION refuse_clarification_removal();
