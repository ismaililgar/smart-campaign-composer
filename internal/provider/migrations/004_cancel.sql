-- A key without a record can be cancelled. Its row stays for good, so that no
-- message with the key is ever delivered; it has no channel and no content.
ALTER TABLE messages DROP CONSTRAINT messages_state_check,
    ADD CONSTRAINT messages_state_check CHECK (state IN ('accepted', 'refused', 'cancelled'));
-- The limit no longer looks for requests by their time in the database.
DROP INDEX requests_passed;
