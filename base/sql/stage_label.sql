-- What people read of a stage whose name another has: name is what tells it from every other, label what it is called.
ALTER TABLE stage ADD COLUMN label TEXT;
ALTER TABLE stage ADD COLUMN said TEXT GENERATED ALWAYS AS (coalesce(label, name)) VIRTUAL;
