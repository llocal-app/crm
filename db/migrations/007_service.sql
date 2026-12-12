-- Service: a stand-in mailbox that answers as Google's and Microsoft's do, for tests and the
-- demo; and the address and name a customer gives on a case form (Web Email, Web Name), which
-- become or match the case's contact.
PRAGMA legacy_alter_table = ON;
ALTER TABLE integration RENAME TO integration_was;
CREATE TABLE integration (
  id          INTEGER PRIMARY KEY,
  kind        TEXT NOT NULL UNIQUE CHECK (kind IN ('google', 'microsoft', 'slack', 'zoom', 'salesforce', 'hubspot', 'zendesk', 'standin')),
  client_id   TEXT NOT NULL DEFAULT '',     -- the app's id there
  tenant      TEXT NOT NULL DEFAULT '',     -- which tenant, account, org or subdomain there
  secret      BLOB,                         -- sealed: a client secret, a private key, a signing secret
  public_key  TEXT,                         -- Microsoft: the certificate to upload there, so no secret crosses
  state       TEXT NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'ready', 'failing')),
  tested_at   TEXT CHECK (tested_at IS strftime('%Y-%m-%dT%H:%M:%SZ', tested_at)),   -- Test last turned green
  tested_as   TEXT,                         -- the address or account that answered
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
) STRICT;
INSERT INTO integration SELECT * FROM integration_was;
DROP TABLE integration_was;
PRAGMA legacy_alter_table = OFF;

ALTER TABLE support_case ADD COLUMN supplied_email TEXT;
ALTER TABLE support_case ADD COLUMN supplied_name TEXT;
INSERT INTO _field (id, object_id, name, column_name, alias, only_for_id, label, type, is_tracked) VALUES
  (1721, 17, 'supplied_email', 'supplied_email', 'SuppliedEmail', NULL, 'Web Email', 'email', 0),
  (1722, 17, 'supplied_name', 'supplied_name', 'SuppliedName', NULL, 'Web Name', 'text', 0);
INSERT INTO _section_field (section_id, field_id, position) VALUES (34, 1721, 13), (34, 1722, 14);
