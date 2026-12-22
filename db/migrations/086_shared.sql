-- What a person saves is shared with whom they say, starred by whoever wants it near, and a
-- dashboard holds more than reports.
CREATE TABLE share (
  kind      TEXT NOT NULL,              -- report, dashboard, view, or an app's own saved thing
  thing     INTEGER NOT NULL,           -- its row, whose table's delete takes this with it
  audience  TEXT NOT NULL,              -- everyone, user, team, or one an app registers
  whom      TEXT NOT NULL DEFAULT '',   -- which of them; '' for everyone
  can_edit  INTEGER NOT NULL DEFAULT 0 CHECK (can_edit IN (0, 1)),
  PRIMARY KEY (kind, thing, audience, whom)
) STRICT, WITHOUT ROWID;

CREATE TABLE star (
  user_id  INTEGER NOT NULL REFERENCES _user(id),
  kind     TEXT NOT NULL,
  thing    INTEGER NOT NULL,
  PRIMARY KEY (user_id, kind, thing)
) STRICT, WITHOUT ROWID;

INSERT INTO share (kind, thing, audience) SELECT 'report', id, 'everyone' FROM report WHERE folder_id IS NOT NULL AND template IS NULL;
INSERT INTO share (kind, thing, audience) SELECT 'dashboard', id, 'everyone' FROM dashboard WHERE folder_id IS NOT NULL AND template IS NULL;
INSERT INTO share (kind, thing, audience) SELECT 'view', id, 'everyone' FROM _list_view WHERE user_id IS NULL AND is_standard = 0;

ALTER TABLE _list_view ADD COLUMN group_field_id INTEGER REFERENCES _field(id);

CREATE TABLE view_columns (
  user_id       INTEGER NOT NULL REFERENCES _user(id),
  list_view_id  INTEGER NOT NULL REFERENCES _list_view(id) ON DELETE CASCADE,
  columns       TEXT NOT NULL,          -- JSON, as _list_view.columns: the ones this person wants there
  PRIMARY KEY (user_id, list_view_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX view_columns_view ON view_columns (list_view_id);

ALTER TABLE dashboard ADD COLUMN is_start INTEGER NOT NULL DEFAULT 0 CHECK (is_start IN (0, 1));
CREATE UNIQUE INDEX dashboard_start ON dashboard (is_start) WHERE is_start = 1;
ALTER TABLE dashboard ADD COLUMN period TEXT NOT NULL DEFAULT 'this_quarter';

ALTER TABLE dashboard_tile RENAME TO dashboard_tile_was;
CREATE TABLE dashboard_tile (
  id            INTEGER PRIMARY KEY,
  dashboard_id  INTEGER NOT NULL REFERENCES dashboard(id) ON DELETE CASCADE,
  kind          TEXT NOT NULL DEFAULT 'report',   -- the gadget it holds
  report_id     INTEGER REFERENCES report(id) ON DELETE CASCADE,
  settings      TEXT NOT NULL DEFAULT '{}',       -- JSON: what the gadget was told
  title         TEXT NOT NULL DEFAULT '',
  chart         TEXT NOT NULL DEFAULT '{}',
  position      INTEGER NOT NULL DEFAULT 0,
  width         INTEGER NOT NULL DEFAULT 1 CHECK (width BETWEEN 1 AND 4),
  height        INTEGER NOT NULL DEFAULT 1 CHECK (height BETWEEN 1 AND 4)
) STRICT;
INSERT INTO dashboard_tile (id, dashboard_id, report_id, title, chart, position, width, height)
  SELECT id, dashboard_id, report_id, title, chart, position, width, height FROM dashboard_tile_was;
DROP TABLE dashboard_tile_was;
CREATE INDEX dashboard_tile_dashboard ON dashboard_tile (dashboard_id, position);
CREATE INDEX dashboard_tile_report ON dashboard_tile (report_id);
