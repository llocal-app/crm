-- What the desk keeps of each case for its reports, written at the moment it happens: how long
-- the first reply and the solution took in business time, when a promise first ran out, and the
-- customer's rating as the words they pressed, Good or Bad.
ALTER TABLE support_case ADD COLUMN first_reply_minutes INTEGER;
ALTER TABLE support_case ADD COLUMN solve_minutes INTEGER;
ALTER TABLE support_case ADD COLUMN breached_at TEXT CHECK (breached_at IS strftime('%Y-%m-%dT%H:%M:%SZ', breached_at));
ALTER TABLE support_case ADD COLUMN rated TEXT;
UPDATE support_case SET rated = CASE WHEN satisfaction >= 4 THEN 'Good' WHEN satisfaction <= 2 THEN 'Bad' END;
ALTER TABLE support_case DROP COLUMN satisfaction;
ALTER TABLE support_case RENAME COLUMN rated TO satisfaction;
CREATE INDEX support_case_breached ON support_case (breached_at) WHERE breached_at IS NOT NULL;
UPDATE sla_timer SET breached_at = due_at WHERE breached_at IS NOT NULL AND due_at IS NOT NULL;

UPDATE _field SET type = 'picklist', scale = NULL, help = 'What the customer pressed when asked how we did.' WHERE id = 1719;
INSERT INTO _picklist_value (field_id, value, label, position) VALUES (1719, 'Good', 'Good', 1), (1719, 'Bad', 'Bad', 2);
INSERT INTO _field (id, object_id, name, column_name, label, help, type, is_read_only) VALUES
  (1723, 17, 'first_reply_minutes', 'first_reply_minutes', 'Time to First Reply', 'Business hours from when the case came in to our first reply.', 'number', 1),
  (1724, 17, 'solve_minutes', 'solve_minutes', 'Time to Solve', 'Business hours from when the case came in to when it was solved.', 'number', 1),
  (1725, 17, 'breached_at', 'breached_at', 'Breached', 'When one of its promises first ran out.', 'datetime', 1);
INSERT INTO _section_field (section_id, field_id, position) VALUES (36, 1723, 14), (36, 1724, 15), (36, 1725, 16);
UPDATE support_case SET breached_at = (SELECT min(breached_at) FROM sla_timer WHERE case_id = support_case.id);
