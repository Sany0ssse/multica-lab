DROP TRIGGER IF EXISTS studio_delete ON issue;
DROP FUNCTION IF EXISTS clear_issue_studio();
DROP TRIGGER IF EXISTS studio_completion ON issue;
DROP FUNCTION IF EXISTS guard_studio_completion();
DROP FUNCTION IF EXISTS studio_plan_ready(issue);
DROP FUNCTION IF EXISTS studio_scope(issue);
DROP TABLE IF EXISTS issue_studio;
