-- A campaign and the attempt that prepares its segment. A new row starts its
-- first attempt by itself: the app adds nothing but the brief.
CREATE TABLE campaigns (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    brief           text NOT NULL,
    state           text NOT NULL DEFAULT 'preparing'
                    CHECK (state IN ('preparing', 'ready', 'question', 'unsupported', 'not_recognized', 'failed')),
    rule            jsonb,
    message         text NOT NULL DEFAULT '', -- the question or the reason
    attempt         integer NOT NULL DEFAULT 1,
    attempt_ends_at timestamptz NOT NULL DEFAULT now() + interval '70 seconds',
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT campaigns_rule_when_ready CHECK ((state = 'ready') = (rule IS NOT NULL))
);

GRANT SELECT, INSERT (brief), UPDATE (state, rule, message, attempt, attempt_ends_at) ON campaigns TO campaign_app;
