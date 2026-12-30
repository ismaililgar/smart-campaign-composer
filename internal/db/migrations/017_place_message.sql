-- A place remembers the message of its request: a late one counts as long as the
-- message is open, and is freed when the provider says the request arrived.
ALTER TABLE send_places ADD COLUMN message_id bigint; -- null: freed with an answer, or never held

GRANT UPDATE (message_id) ON send_places TO campaign_worker;
