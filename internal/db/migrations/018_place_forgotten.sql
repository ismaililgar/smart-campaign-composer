-- A place given again keeps the ids of the messages whose earlier requests still
-- count: those may still arrive.
ALTER TABLE send_places ADD COLUMN forgotten bigint[] NOT NULL DEFAULT '{}'; -- one id for each request

GRANT UPDATE (forgotten) ON send_places TO campaign_worker;

-- Whether a request of message whose fate is not known counts at that time of
-- the steady clock: while the message is open, and once it is decided until its
-- last lease ends, which next_at keeps.
CREATE FUNCTION request_counts(message bigint, at timestamptz) RETURNS boolean
    LANGUAGE sql STABLE STRICT AS $$
    SELECT EXISTS (SELECT FROM messages m WHERE m.id = message AND (m.state = 'sending' OR m.next_at > at))
$$;
