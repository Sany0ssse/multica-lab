package teaminsights

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Reader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Scope struct {
	Workspace  pgtype.UUID
	Viewer     pgtype.UUID
	Project    pgtype.UUID
	Hidden     []pgtype.UUID
	Restricted []string
}

// The query projects only the display fields needed for evidence. In
// particular never return the activity payload or bodies of comments.
type Data struct {
	Window
	Workspace string          `json:"workspace"`
	Project   string          `json:"project"`
	Workers   json.RawMessage `json:"workers"`
	Projects  json.RawMessage `json:"projects"`
	Issues    json.RawMessage `json:"issues"`
	Events    json.RawMessage `json:"events"`
}

func Read(ctx context.Context, db Reader, scope Scope, window Window) (Data, error) {
	d := Data{Window: window}
	var oversized bool
	err := db.QueryRow(ctx, readSQL, scope.Workspace, scope.Viewer, scope.Project, scope.Hidden, scope.Restricted, window.From, window.To, window.Previous, window.Timezone).
		Scan(&d.Workspace, &d.Project, &d.Workers, &d.Projects, &d.Issues, &d.Events, &oversized)
	if err != nil {
		return Data{}, err
	}
	if oversized {
		return Data{}, ErrSize
	}
	return d, nil
}

// One snapshot for the roster, issues, blockers, and dated activity. Access
// lists come from the standard workspace policy. Recheck project membership
// here as well so a concurrent change to private cannot widen the result.
// Worker keys include their type: a user and an agent can share a UUID.
// Restrict the evidence before aggregation. An inaccessible blocker never
// contributes even one count. Closed issues remain linkable for activity.
const readSQL = `
WITH viewer AS (
  SELECT w.id, w.issue_prefix
  FROM workspace w JOIN member m ON m.workspace_id=w.id
  WHERE w.id=$1 AND m.user_id=$2 AND m.role IN ('owner','admin','member')
), projects AS (
  SELECT p.id, p.title FROM project p JOIN viewer v ON v.id=p.workspace_id
  WHERE NOT (p.id=ANY(COALESCE($4::uuid[],'{}')))
    AND (p.visibility='workspace' OR EXISTS (
      SELECT 1 FROM project_member pm WHERE pm.workspace_id=p.workspace_id
        AND pm.project_id=p.id AND pm.user_id=$2
    ))
), workers AS (
  SELECT 'member:'||m.user_id AS key, u.name, 'member' AS kind
  FROM member m JOIN "user" u ON u.id=m.user_id JOIN viewer v ON v.id=m.workspace_id
  WHERE m.role IN ('member','admin','owner')
  UNION ALL
  SELECT 'agent:'||a.id, a.name, 'agent'
  FROM agent a JOIN viewer v ON v.id=a.workspace_id
  WHERE a.kind='user' AND a.archived_at IS NULL
    AND NOT (a.id::text=ANY(COALESCE($5::text[],'{}')))
  UNION ALL
  SELECT 'squad:'||s.id, s.name, 'squad'
  FROM squad s JOIN viewer v ON v.id=s.workspace_id WHERE s.archived_at IS NULL
), visible AS (
  SELECT i.id, v.issue_prefix||'-'||i.number AS identifier, i.title, i.status,
         COALESCE(st.category,CASE i.status WHEN 'done' THEN 'done' WHEN 'cancelled' THEN 'closed'
              WHEN 'todo' THEN 'unstarted' WHEN 'backlog' THEN 'unstarted' ELSE 'started' END) AS category,
         COALESCE(i.project_id::text,'') AS project, COALESCE(w.key,'other') AS worker,
         i.created_at, i.status_changed_at, i.due_date
  FROM issue i JOIN viewer v ON i.workspace_id=v.id
  LEFT JOIN issue_status st ON st.workspace_id=i.workspace_id AND st.key=i.status
  LEFT JOIN workers w ON w.key=i.assignee_type||':'||i.assignee_id
  WHERE i.project_id IS NULL OR EXISTS (SELECT 1 FROM projects p WHERE p.id=i.project_id)
), selected AS (
  SELECT * FROM visible WHERE $3::uuid IS NULL OR project=$3::uuid::text
), activity AS (
  SELECT l.issue_id, l.actor_type||':'||l.actor_id AS worker, l.created_at, 0 AS comments
  FROM activity_log l
  WHERE l.workspace_id=$1 AND l.issue_id IS NOT NULL AND l.actor_id IS NOT NULL
    AND l.created_at >= ($6::text::date::timestamp AT TIME ZONE $9)
    AND l.created_at < ((($7::text::date+1)::timestamp) AT TIME ZONE $9)
    AND l.action NOT IN ('comment_added','comment_created','commented','task_failed','task_completed')
  UNION ALL
  SELECT c.issue_id, c.author_type||':'||c.author_id, c.created_at, 1
  FROM comment c WHERE c.workspace_id=$1 AND c.deleted_at IS NULL
    AND c.type IN ('comment','progress_update')
    AND c.created_at >= ($6::text::date::timestamp AT TIME ZONE $9)
    AND c.created_at < ((($7::text::date+1)::timestamp) AT TIME ZONE $9)
), events AS (
  SELECT a.issue_id AS issue, w.key AS worker, (a.created_at AT TIME ZONE $9)::date AS day,
         count(*) AS count, sum(a.comments) AS comments
  FROM activity a JOIN selected i ON i.id=a.issue_id JOIN workers w ON w.key=a.worker
  GROUP BY a.issue_id,w.key,(a.created_at AT TIME ZONE $9)::date
  LIMIT 50001
), dated AS (
  SELECT i.*, CASE WHEN i.category='done' THEN (
    COALESCE((
     SELECT max(l.created_at) FROM activity_log l WHERE l.workspace_id=$1 AND l.issue_id=i.id
      AND l.action='status_changed' AND l.details->>'to'=i.status
    ),i.status_changed_at) AT TIME ZONE $9)::date END AS completed
  FROM selected i
), relevant AS (
  SELECT * FROM dated i
  WHERE i.category NOT IN ('done','closed')
     OR i.completed BETWEEN COALESCE(NULLIF($8::text,''),$6::text)::date AND $7::text::date
     OR EXISTS (SELECT 1 FROM events e WHERE e.issue=i.id)
  LIMIT 10001
), limits AS (
  SELECT (SELECT count(*) FROM relevant)>10000 OR (SELECT count(*) FROM events)>50000 AS too_many
), blockers AS (
  SELECT b.issue_id, array_agg(DISTINCT target.identifier ORDER BY target.identifier) AS refs
  FROM effective_issue_blocker b
  JOIN relevant i ON b.issue_id=i.id
  JOIN visible target ON target.id=b.blocker_issue_id
  WHERE b.workspace_id=$1 AND target.category NOT IN ('done','closed') AND i.category NOT IN ('done','closed')
  GROUP BY b.issue_id
), evidence AS (
  SELECT i.id,i.identifier,i.title,i.worker,i.project,i.status,i.category,
   (i.created_at AT TIME ZONE $9)::date AS created, i.due_date AS due,
   CASE WHEN i.completed BETWEEN COALESCE(NULLIF($8::text,''),$6::text)::date AND $7::text::date THEN i.completed END AS completed,
   COALESCE(b.refs,'{}') AS blockers
  FROM relevant i LEFT JOIN blockers b ON b.issue_id=i.id
)
SELECT v.id::text, COALESCE($3::uuid::text,''),
  COALESCE((SELECT jsonb_agg(w ORDER BY w.name,w.key) FROM workers w),'[]'),
  COALESCE((SELECT jsonb_agg(p ORDER BY p.title,p.id) FROM projects p),'[]'),
  CASE WHEN too_many THEN '[]'::jsonb ELSE COALESCE((SELECT jsonb_agg(i ORDER BY i.identifier) FROM evidence i),'[]') END,
  CASE WHEN too_many THEN '[]'::jsonb ELSE COALESCE((SELECT jsonb_agg(e ORDER BY e.day,e.worker,e.issue) FROM events e),'[]') END,
  too_many
FROM viewer v CROSS JOIN limits
WHERE $3::uuid IS NULL OR EXISTS (SELECT 1 FROM projects p WHERE p.id=$3)
`
