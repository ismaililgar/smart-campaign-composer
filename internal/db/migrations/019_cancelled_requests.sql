-- A message cancelled at the provider, or uncertain for good, is decided, but
-- its earlier request may still be in the network.

-- Whether a request of message may still be out at that time of the steady
-- clock: the message is open, or it is uncertain or was cancelled at the
-- provider and its last lease, which next_at keeps, ended less than 40 minutes
-- before.
CREATE FUNCTION still_out(message bigint, at timestamptz) RETURNS boolean
    LANGUAGE sql STABLE STRICT AS $$
    SELECT EXISTS (SELECT FROM messages m WHERE m.id = message AND (m.state = 'sending'
        OR m.next_at > at - interval '40 minutes'
            AND (m.state = 'uncertain'
                OR EXISTS (SELECT FROM attempts a WHERE a.message_id = m.id AND a.outcome = 'no_record'))))
$$;

-- Whether a request of message whose fate is not known counts: while it may
-- still be out, and once the message is decided until its last lease ends.
CREATE OR REPLACE FUNCTION request_counts(message bigint, at timestamptz) RETURNS boolean
    LANGUAGE sql STABLE STRICT AS $$
    SELECT still_out(message, at)
        OR EXISTS (SELECT FROM messages m WHERE m.id = message AND m.next_at > at)
$$;
