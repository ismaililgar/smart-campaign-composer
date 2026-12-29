-- Whether the stored texts were typed by hand: a new production would delete them.
ALTER TABLE campaigns ADD COLUMN texts_typed boolean NOT NULL DEFAULT false;

GRANT UPDATE (texts_typed) ON campaigns TO campaign_app;
