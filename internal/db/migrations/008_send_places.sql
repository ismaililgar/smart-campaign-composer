-- The places of the requests that wait for the provider: a request holds one
-- from its slot until it is known not to be on its way any more. 10 of a channel
-- are held at once. The other rows are there while freed places count as late.
CREATE TABLE send_places (
    channel    text NOT NULL REFERENCES send_slots (channel),
    place      integer NOT NULL,
    held_until timestamptz NOT NULL DEFAULT '-infinity', -- -infinity: not held
    late_until timestamptz NOT NULL DEFAULT '-infinity', -- what was sent from it may arrive until then
    token      bigint NOT NULL DEFAULT 0,                -- goes up with every holder
    PRIMARY KEY (channel, place)
);
INSERT INTO send_places (channel, place)
    SELECT channel, place FROM send_slots, generate_series(1, 60) AS place;

GRANT SELECT, UPDATE (held_until, late_until, token) ON send_places TO campaign_worker;
