-- The bell's count reads only what is unread, and with it the record each is about, so it
-- costs what is waiting rather than every notice a person has ever had.
CREATE INDEX notification_unread ON notification (user_id, record_id) WHERE read_at IS NULL;
