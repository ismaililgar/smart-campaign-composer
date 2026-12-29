-- The app reads what became of the attempts: the speed of a campaign and the
-- totals of /metrics. Not the reasons, and it changes nothing.
GRANT SELECT (message_id, number, ended_at, outcome) ON attempts TO campaign_app;
