-- A notice that goes by mail: its row in the outbox names it, so that sending it marks it mailed.
ALTER TABLE outbox ADD COLUMN notification_id INTEGER REFERENCES notification(id) ON DELETE CASCADE;   -- a notice: the bell's line it mails
CREATE INDEX outbox_notification ON outbox (notification_id) WHERE notification_id IS NOT NULL;
