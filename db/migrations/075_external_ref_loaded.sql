-- A record's values as the last load from there wrote them, so a later pull writes a field that
-- changed there only where nobody here has changed it since.
ALTER TABLE external_ref ADD COLUMN loaded TEXT;
