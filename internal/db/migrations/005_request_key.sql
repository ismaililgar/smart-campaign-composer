-- The key the page makes for a brief. A request that arrives again finds its
-- campaign instead of storing a second one, which could be sent a second time.
ALTER TABLE campaigns ADD COLUMN request_key uuid UNIQUE;

GRANT INSERT (request_key) ON campaigns TO campaign_app;
