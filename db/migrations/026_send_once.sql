-- Mail written from a record: who is copied unseen by the others, and the composer's own key
-- for a message, so that sending it twice (a second press, a request tried again) sends it once.
ALTER TABLE outbox ADD COLUMN bcc_addresses TEXT NOT NULL DEFAULT '[]';
ALTER TABLE outbox ADD COLUMN send_key TEXT;
CREATE UNIQUE INDEX outbox_send_key ON outbox (user_id, send_key) WHERE send_key IS NOT NULL;
