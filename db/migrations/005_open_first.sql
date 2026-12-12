-- kit: foreign_keys=on
-- A person's own opportunities lead with the open ones, the soonest to close first; the closed follow.
UPDATE _list_view SET sort = '[{"field": 817, "desc": false}, {"field": 806, "desc": false}]' WHERE object_id = 8 AND name = 'Mine' AND is_standard = 1;
