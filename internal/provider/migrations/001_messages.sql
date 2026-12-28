-- One row for each idempotency key. Writing the row is the delivery.
CREATE TABLE messages (
    key     text        PRIMARY KEY,
    id      bigint      GENERATED ALWAYS AS IDENTITY,
    channel text        NOT NULL,
    address text        NOT NULL,
    subject text        NOT NULL,
    body    text        NOT NULL,
    state   text        NOT NULL CHECK (state IN ('accepted', 'refused')),
    reason  text        NOT NULL DEFAULT '',
    at      timestamptz NOT NULL DEFAULT clock_timestamp()
);
