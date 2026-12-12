-- The change an Ask holds: what was sent, made as its asker once the approver says yes.
ALTER TABLE approval ADD COLUMN held TEXT;
