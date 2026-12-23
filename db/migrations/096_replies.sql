-- A note may answer another. It is one more item of the same conversation, so whoever reads the one reads the other, and nobody else.
ALTER TABLE item ADD COLUMN answers_id INTEGER;   -- the note it answers, which may be in the bin. NULL: it answers none
