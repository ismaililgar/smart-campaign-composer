-- When a request that passed was known to be committed, by the clock of the
-- machine since its boot; null until then. boot says which boot that was.
ALTER TABLE requests ADD settled bigint, ADD boot text;
CREATE INDEX requests_order ON requests (channel, id) WHERE passed;
CREATE INDEX requests_unsettled ON requests (channel, id) WHERE passed AND settled IS NULL;
