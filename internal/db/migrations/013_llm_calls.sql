-- What every call of the LLM cost, and how it ended. The token counts are those
-- the API had named when the call ended: of a call that was cut off, the output
-- may have been more. Read by the owner only.
CREATE TABLE llm_calls (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    campaign_id        bigint NOT NULL REFERENCES campaigns (id),
    purpose            text NOT NULL,
    attempt            integer NOT NULL, -- of the segment or of the content
    model              text NOT NULL,
    input_tokens       bigint NOT NULL,
    output_tokens      bigint NOT NULL, -- the thinking too
    cache_read_tokens  bigint NOT NULL,
    cache_write_tokens bigint NOT NULL,
    ended              text NOT NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT llm_calls_purpose CHECK (purpose IN ('segment', 'content')),
    CONSTRAINT llm_calls_ended CHECK (ended IN ('answered', 'busy', 'access', 'refused', 'broken',
        'ended_by_us', 'time_over', 'brief_not_readable'))
);

GRANT INSERT (campaign_id, purpose, attempt, model, input_tokens, output_tokens, cache_read_tokens,
    cache_write_tokens, ended) ON llm_calls TO campaign_app;
