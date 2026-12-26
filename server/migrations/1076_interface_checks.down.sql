DROP INDEX IF EXISTS studio_interface_queue;
CREATE OR REPLACE FUNCTION studio_plan_ready(i issue) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT NOT EXISTS (
   SELECT 1 FROM issue_studio s, jsonb_array_elements(s.data->'criteria') c
   WHERE s.issue_id=i.id AND s.workspace_id=i.workspace_id
     AND ((c->>'result') IS DISTINCT FROM 'pass' OR (c->>'scope') IS DISTINCT FROM studio_scope(i)
          OR coalesce(btrim(c->>'evidence'),'')='')
 )
$$;
