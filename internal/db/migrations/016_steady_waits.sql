-- The waits are measured by the steady clock (015).

ALTER TABLE campaigns ALTER COLUMN attempt_ends_at SET DEFAULT steady_now() + interval '70 seconds';

-- As in 009, but what waits is due by the steady clock.
CREATE OR REPLACE FUNCTION apply_stop() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    UPDATE public.messages SET
        state = CASE WHEN state = 'queued' THEN 'cancelled' ELSE state END,
        reason = CASE WHEN state = 'queued' THEN 'stopped' ELSE reason END,
        next_at = CASE WHEN state = 'sending' THEN steady_now() ELSE next_at END
    WHERE campaign_id = NEW.campaign_id AND (state = 'queued' OR state = 'sending' AND waiting);
    RETURN NULL;
END $$;
