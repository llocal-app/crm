-- The company's Slack app's own person there, as its Test found it: the app joining or leaving
-- a conversation, which Slack tells the CRM of, lists the app's conversations again at once.
ALTER TABLE integration ADD COLUMN bot_user TEXT NOT NULL DEFAULT '';
