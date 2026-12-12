-- The bell runs newest first by when each line was made, and a page of it reads the newest
-- few pages' worth of its person's lines in that order.
DROP INDEX notification_user;
CREATE INDEX notification_user ON notification (user_id, created_at, id);
