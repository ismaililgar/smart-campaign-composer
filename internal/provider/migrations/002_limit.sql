-- One row for each channel: locking it lets one request at a time be judged.
CREATE TABLE channels (name text PRIMARY KEY);
INSERT INTO channels VALUES ('sms'), ('email');

-- Every request received. Those that passed the limit count for it.
CREATE TABLE requests (
    id      bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at      timestamptz NOT NULL,
    channel text,
    key     text,
    passed  boolean     NOT NULL,
    outcome text        NOT NULL
);
CREATE INDEX requests_passed ON requests (channel, at) WHERE passed;
