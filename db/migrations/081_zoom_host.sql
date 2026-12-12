-- Who hosts a person's Zoom meetings when their address here isn't a user's in the company's Zoom
-- account: the Zoom user an Admin linked them to. Everyone else is that account's user by email.
CREATE TABLE zoom_host (
  user_id    INTEGER PRIMARY KEY REFERENCES _user(id),
  zoom_email TEXT NOT NULL CHECK (zoom_email = lower(zoom_email) AND zoom_email LIKE '%_@_%'),   -- the Zoom user, by the address Zoom lists them at
  linked_by  INTEGER REFERENCES _user(id),
  linked_at  TEXT NOT NULL CHECK (linked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', linked_at))
) STRICT;
CREATE INDEX zoom_host_linked_by ON zoom_host (linked_by) WHERE linked_by IS NOT NULL;
