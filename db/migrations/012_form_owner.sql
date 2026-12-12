-- Who gets what a form makes, so a web lead always has an owner: a person, or a team in turn
-- (turn_id is who had the last). A form saved with neither goes to whoever saved it.
ALTER TABLE form ADD COLUMN owner_id INTEGER REFERENCES _user(id) ON DELETE SET NULL;
ALTER TABLE form ADD COLUMN owner_team_id INTEGER REFERENCES _group(id) ON DELETE SET NULL;
ALTER TABLE form ADD COLUMN turn_id INTEGER REFERENCES _user(id) ON DELETE SET NULL;
CREATE INDEX form_owner ON form (owner_id) WHERE owner_id IS NOT NULL;
CREATE INDEX form_owner_team ON form (owner_team_id) WHERE owner_team_id IS NOT NULL;
CREATE INDEX form_turn ON form (turn_id) WHERE turn_id IS NOT NULL;
