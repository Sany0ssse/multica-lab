-- Issue evidence, prompts and agent cursors can contain project-private
-- context. Moving the issue cannot transfer those records to another team.
CREATE TRIGGER studio_project_boundary AFTER UPDATE OF project_id,workspace_id ON issue
 FOR EACH ROW WHEN (OLD.project_id IS DISTINCT FROM NEW.project_id OR
 OLD.workspace_id IS DISTINCT FROM NEW.workspace_id) EXECUTE FUNCTION clear_issue_studio();
