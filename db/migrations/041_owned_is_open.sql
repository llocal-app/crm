-- A case someone has is not New: taken or given, it is Open. The engine keeps this for every
-- write from here on; this brings the cases already there to it.
UPDATE support_case SET stage_id = (SELECT o.id FROM stage n JOIN stage o ON o.pipeline_id = n.pipeline_id AND o.category = 'open' AND o.is_active = 1
    WHERE n.id = support_case.stage_id ORDER BY o.position LIMIT 1)
  WHERE stage_id IN (SELECT n.id FROM stage n WHERE n.category = 'new' AND EXISTS (SELECT 1 FROM stage o WHERE o.pipeline_id = n.pipeline_id AND o.category = 'open' AND o.is_active = 1))
    AND (SELECT owner_id FROM record WHERE record.id = support_case.id) IS NOT NULL;
