-- The clock of the waits: one row that every worker and the api move on.
CREATE TABLE steady_clock (
    one     boolean     PRIMARY KEY DEFAULT true CHECK (one),
    at      timestamptz, -- the time of this clock; null until it was first moved
    seen_at timestamptz  -- what the clock of the database said then
);
INSERT INTO steady_clock DEFAULT VALUES;

CREATE FUNCTION steady_now() RETURNS timestamptz LANGUAGE sql VOLATILE AS $$ SELECT clock_timestamp() $$;
