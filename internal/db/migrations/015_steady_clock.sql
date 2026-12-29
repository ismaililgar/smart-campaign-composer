-- The clock of the waits: one row that every worker and the api move on.
CREATE TABLE steady_clock (
    one     boolean     PRIMARY KEY DEFAULT true CHECK (one),
    at      timestamptz, -- the time of this clock; null until it was first moved
    seen_at timestamptz  -- what the clock of the database said then
);
INSERT INTO steady_clock DEFAULT VALUES;

GRANT SELECT, UPDATE (at, seen_at) ON steady_clock TO campaign_app, campaign_worker;

-- The time of the waits: it goes on from the last beat, by a second at most, so
-- a jump of the clock of the server moves it no further. The clock of the server
-- itself until the first beat.
CREATE FUNCTION steady_now() RETURNS timestamptz LANGUAGE sql VOLATILE AS $$
    SELECT coalesce(
        (SELECT at + greatest(least(clock_timestamp() - seen_at, '1 second'), '0') FROM steady_clock),
        clock_timestamp())
$$;
