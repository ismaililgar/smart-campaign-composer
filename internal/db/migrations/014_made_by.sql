-- Which LLM made the stored rule and the stored texts. Until now only the mock
-- has answered. The default fills the existing rows without an update, which an
-- approved campaign would refuse.
ALTER TABLE campaigns
    ADD COLUMN segment_by text NOT NULL DEFAULT 'mock',
    ADD COLUMN content_by text NOT NULL DEFAULT 'mock';
ALTER TABLE campaigns
    ALTER COLUMN segment_by SET DEFAULT '',
    ALTER COLUMN content_by SET DEFAULT '';
-- An approved campaign has both a rule and a text.
UPDATE campaigns SET segment_by = '' WHERE rule IS NULL AND approved_at IS NULL;
UPDATE campaigns SET content_by = ''
WHERE sms_text = '' AND email_subject = '' AND email_body = '' AND approved_at IS NULL;

GRANT UPDATE (segment_by, content_by) ON campaigns TO campaign_app;
