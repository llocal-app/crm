-- An app's own step may wait for approval too. It asks several people at once, a round, and each answers for themselves.
ALTER TABLE approval ADD COLUMN kind TEXT;       -- NULL: a flow asked
ALTER TABLE approval ADD COLUMN round INTEGER;
DROP INDEX approval_pending;
CREATE UNIQUE INDEX approval_pending ON approval (record_id, coalesce(kind, ''), coalesce(round, 0), iif(kind IS NULL, 0, approver_id)) WHERE state = 'pending';
