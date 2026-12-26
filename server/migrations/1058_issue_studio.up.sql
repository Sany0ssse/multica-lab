-- Only a human member can opt into a plan. The issue row serializes all
-- edits with status changes, including batch updates and agent completions.
CREATE TABLE issue_studio (
    issue_id uuid NOT NULL,
    workspace_id uuid NOT NULL,
    version bigint NOT NULL,
    data jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- Stable across a board move. Different content, project scopes and PR tips
-- must never inherit the previous human acceptance.
CREATE FUNCTION studio_scope(i issue) RETURNS text LANGUAGE sql STABLE AS $$
 SELECT encode(sha256(convert_to(jsonb_build_array(
    i.id, i.workspace_id, i.project_id, i.title, i.description, i.acceptance_criteria,
    (SELECT jsonb_agg(jsonb_build_array(pr.id,pr.head_sha) ORDER BY pr.id)
     FROM issue_pull_request l JOIN github_pull_request pr ON pr.id=l.pull_request_id
     WHERE l.issue_id=i.id AND pr.workspace_id=i.workspace_id AND pr.state <> 'closed')
 )::text,'UTF8')), 'hex')
$$;

CREATE FUNCTION studio_plan_ready(i issue) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT NOT EXISTS (
   SELECT 1 FROM issue_studio s, jsonb_array_elements(s.data->'criteria') c
   WHERE s.issue_id=i.id AND s.workspace_id=i.workspace_id
     AND ((c->>'result') IS DISTINCT FROM 'pass' OR (c->>'scope') IS DISTINCT FROM studio_scope(i)
          OR coalesce(btrim(c->>'evidence'),'')='')
 )
$$;

CREATE FUNCTION guard_studio_completion() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.status IS DISTINCT FROM OLD.status AND
    (NEW.status='done' OR EXISTS (SELECT 1 FROM issue_status WHERE workspace_id=NEW.workspace_id AND key=NEW.status AND category='done'))
    AND (NOT studio_plan_ready(NEW) OR EXISTS (
        SELECT 1 FROM issue_studio WHERE issue_id=NEW.id AND workspace_id=NEW.workspace_id
        AND data->'pipeline'->>'stage' IN ('execute','review','rework','ci')
    )) THEN
   RAISE EXCEPTION 'studio acceptance required' USING ERRCODE='P0001';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER studio_completion BEFORE UPDATE OF status ON issue
 FOR EACH ROW EXECUTE FUNCTION guard_studio_completion();

CREATE FUNCTION clear_issue_studio() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 DELETE FROM issue_studio WHERE issue_id=OLD.id AND workspace_id=OLD.workspace_id;
 RETURN OLD;
END $$;
CREATE TRIGGER studio_delete AFTER DELETE ON issue FOR EACH ROW EXECUTE FUNCTION clear_issue_studio();
