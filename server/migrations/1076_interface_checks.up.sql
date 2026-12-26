CREATE OR REPLACE FUNCTION studio_plan_ready(i issue) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT NOT EXISTS (
   SELECT 1 FROM issue_studio s, jsonb_array_elements(s.data->'criteria') c
   WHERE s.issue_id=i.id AND s.workspace_id=i.workspace_id
     AND ((c->>'result') IS DISTINCT FROM 'pass' OR (c->>'scope') IS DISTINCT FROM studio_scope(i)
          OR coalesce(btrim(c->>'evidence'),'')='')
 ) AND NOT EXISTS (
   SELECT 1 FROM issue_studio s
   WHERE s.issue_id=i.id AND s.workspace_id=i.workspace_id AND s.data ? 'interface'
    AND ((s.data#>>'{interface,status}') IS DISTINCT FROM 'passed'
      OR (s.data#>>'{interface,scope}') IS DISTINCT FROM studio_scope(i))
 )
$$;

CREATE INDEX studio_interface_queue ON issue_studio(updated_at)
 WHERE data#>>'{interface,status}' IN ('queued','running');
